package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/danielgtaylor/huma/v2/humatest"
)

func TestHealth(t *testing.T) {
	_, api := humatest.New(t, apiConfig())
	Register(api)

	resp := api.Get("/health")
	assertHealthOK(t, resp)
}

func TestNew_ServesHealth(t *testing.T) {
	h := New()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	assertHealthOK(t, rec)
}

// assertHealthOK は、/health が 200 と "status":"ok" を返したことを確かめる。
// $schema を付けるかは BE-06 で決めるので、ここでは見ない。
func assertHealthOK(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	var body struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not JSON: %v", err)
	}
	if body.Status != "ok" {
		t.Errorf("body.status = %q, want %q", body.Status, "ok")
	}
}
