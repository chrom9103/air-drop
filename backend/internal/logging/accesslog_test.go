package logging_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"

	"github.com/chrom9103/air-drop/backend/internal/logging"
)

func decodeLines(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var lines []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("log line is not JSON: %q", line)
		}
		lines = append(lines, m)
	}
	return lines
}

type accessLogTestOutput struct {
	Body struct {
		OK bool `json:"ok"`
	}
}

// newTestRouter は、本番と同じく chi に Huma を載せ、アクセスログを付ける。
// ルートのパターンが Huma 経由でも取れることを確かめるため、/empty 以外は Huma の操作として登録する。
// Huma の設定は結果に影響しないので、server に依存しないよう既定の設定を使う。
func newTestRouter(logger *slog.Logger) http.Handler {
	router := chi.NewRouter()
	router.Use(logging.AccessLog(logger))
	api := humachi.New(router, huma.DefaultConfig("Access Log Test", "1.0.0"))
	huma.Register(api, huma.Operation{
		OperationID: "test-catch",
		Method:      http.MethodPost,
		Path:        "/v1/drops/{id}/catch",
	}, func(_ context.Context, _ *struct {
		ID string `path:"id"`
	}) (*struct{}, error) {
		return nil, huma.Error404NotFound("drop not found")
	})
	huma.Register(api, huma.Operation{
		OperationID: "test-ok",
		Method:      http.MethodGet,
		Path:        "/ok",
	}, func(_ context.Context, _ *struct{}) (*accessLogTestOutput, error) {
		out := &accessLogTestOutput{}
		out.Body.OK = true
		return out, nil
	})
	huma.Register(api, huma.Operation{
		OperationID: "test-fail",
		Method:      http.MethodGet,
		Path:        "/fail",
	}, func(_ context.Context, _ *struct{}) (*struct{}, error) {
		return nil, huma.Error500InternalServerError("test failure")
	})
	// 何も書かないハンドラー。net/http は 200 を返すが、ResponseWriter からはステータスが取れない。
	router.Get("/empty", func(http.ResponseWriter, *http.Request) {})
	return router
}

func TestAccessLog_LogsOnlyAllowedFields(t *testing.T) {
	var buf bytes.Buffer
	h := newTestRouter(logging.New(&buf, slog.LevelDebug))

	// ログに出てはいけない値を、パス・クエリ・ヘッダー・ボディに入れる。
	const (
		dropID = "11111111-2222-3333-4444-555555555555"
		secret = "test-token-not-real"
		query  = "lat=35.5&lng=139.4"
		body   = `{"handle_name":"test-handle"}`
	)
	req := httptest.NewRequest(http.MethodPost, "/v1/drops/"+dropID+"/catch?"+query, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+secret)
	h.ServeHTTP(httptest.NewRecorder(), req)

	out := buf.String()
	for _, forbidden := range []string{dropID, secret, "lat=", "35.5", "test-handle"} {
		if strings.Contains(out, forbidden) {
			t.Errorf("access log contains %q: %s", forbidden, out)
		}
	}

	got := decodeLines(t, &buf)[0]
	want := map[string]any{
		"severity": "WARNING",
		"message":  "request",
		"method":   "POST",
		"route":    "/v1/drops/{id}/catch",
		"status":   float64(http.StatusNotFound),
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %v, want %v", k, got[k], v)
		}
	}
	allowed := map[string]bool{"time": true, "severity": true, "message": true, "method": true, "route": true, "status": true, "duration_ms": true}
	for k := range got {
		if !allowed[k] {
			t.Errorf("unexpected key %q in access log", k)
		}
	}
}

func TestAccessLog_RouteStatusAndSeverity(t *testing.T) {
	tests := []struct {
		name         string
		path         string
		wantRoute    string
		wantStatus   int
		wantSeverity string
	}{
		{"成功", "/ok", "/ok", http.StatusOK, "INFO"},
		{"サーバーのエラー", "/fail", "/fail", http.StatusInternalServerError, "ERROR"},
		{"何も書かないハンドラー", "/empty", "/empty", http.StatusOK, "INFO"},
		{"どのルートにも当たらない", "/no-such-path", "", http.StatusNotFound, "WARNING"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			h := newTestRouter(logging.New(&buf, slog.LevelDebug))

			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))
			if rec.Code != tt.wantStatus {
				t.Fatalf("response status = %d, want %d", rec.Code, tt.wantStatus)
			}

			lines := decodeLines(t, &buf)
			if len(lines) != 1 {
				t.Fatalf("got %d log lines, want 1", len(lines))
			}
			got := lines[0]
			if got["route"] != tt.wantRoute {
				t.Errorf("route = %v, want %q", got["route"], tt.wantRoute)
			}
			if got["status"] != float64(tt.wantStatus) {
				t.Errorf("status = %v, want %d", got["status"], tt.wantStatus)
			}
			if got["severity"] != tt.wantSeverity {
				t.Errorf("severity = %v, want %s", got["severity"], tt.wantSeverity)
			}
			if tt.wantRoute == "" && strings.Contains(buf.String(), tt.path) {
				t.Errorf("unknown route should be logged without the path: %s", buf.String())
			}
		})
	}
}
