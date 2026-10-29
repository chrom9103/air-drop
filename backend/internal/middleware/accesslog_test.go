package middleware_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/chrom9103/air-drop/backend/internal/logging"
	"github.com/chrom9103/air-drop/backend/internal/middleware"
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

// newTestRouter は、chi のルーターにアクセスログを付ける。
// Huma を載せた実際の組み立てでの動きは、internal/server のテストで確かめる。
func newTestRouter(logger *slog.Logger) http.Handler {
	router := chi.NewRouter()
	router.Use(middleware.AccessLog(logger))
	router.Post("/v1/drops/{id}/catch", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	router.Get("/ok", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	router.Get("/fail", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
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
