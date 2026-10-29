package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestNew_ServesHealth は、New が組み立てたハンドラーに /health が登録されていることを確かめる。
// レスポンスの中身は internal/health のテストで確かめる。
func TestNew_ServesHealth(t *testing.T) {
	h := New()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}
