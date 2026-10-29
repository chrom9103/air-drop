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
	"github.com/chrom9103/air-drop/backend/internal/server"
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

// newTestRouter は、本番と同じく chi に Huma を載せ、Huma の操作として登録したルートにアクセスログを付ける。
// ルートのパターンが Huma 経由でも取れることを確かめるため、chi に直接は登録しない。
func newTestRouter(logger *slog.Logger) http.Handler {
	router := chi.NewRouter()
	router.Use(logging.AccessLog(logger))
	api := humachi.New(router, server.APIConfig())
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
	}, func(_ context.Context, _ *struct{}) (*struct{}, error) {
		return nil, nil
	})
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

func TestAccessLog_StatusAndUnknownRoute(t *testing.T) {
	var buf bytes.Buffer
	h := newTestRouter(logging.New(&buf, slog.LevelDebug))

	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/ok", nil))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/no-such-path", nil))

	lines := decodeLines(t, &buf)
	if len(lines) != 2 {
		t.Fatalf("got %d log lines, want 2", len(lines))
	}
	if lines[0]["route"] != "/ok" || lines[0]["severity"] != "INFO" {
		t.Errorf("ok log = %v", lines[0])
	}
	if lines[1]["route"] != "" || lines[1]["status"] != float64(http.StatusNotFound) || strings.Contains(buf.String(), "no-such-path") {
		t.Errorf("unknown route should be logged without the path: %v", lines[1])
	}
}
