package health_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/chrom9103/air-drop/backend/internal/health"
	"github.com/chrom9103/air-drop/backend/internal/testutil"
)

func TestHealth(t *testing.T) {
	api := testutil.NewAPI(t)
	health.Register(api)

	resp := api.Get("/health")
	if resp.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.Code, http.StatusOK)
	}
	// $schema を付けるかは BE-06 で決めるので、ここでは見ない。
	var body struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not JSON: %v", err)
	}
	if body.Status != "ok" {
		t.Errorf("body.status = %q, want %q", body.Status, "ok")
	}
}
