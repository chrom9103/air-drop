package server

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/chrom9103/air-drop/backend/internal/logging"
)

// TestNew_ServesHealth は、New が組み立てたハンドラーに /health が登録され、アクセスログが付いていることを確かめる。
// レスポンスの中身は internal/health のテストで、アクセスログの中身は internal/logging のテストで確かめる。
func TestNew_ServesHealth(t *testing.T) {
	var buf bytes.Buffer
	h := New(logging.New(&buf, slog.LevelInfo))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}

	var log map[string]any
	if err := json.Unmarshal(buf.Bytes(), &log); err != nil {
		t.Fatalf("access log is not a single JSON line: %q", buf.String())
	}
	if log["route"] != "/health" {
		t.Errorf("access log route = %v, want /health", log["route"])
	}
}
