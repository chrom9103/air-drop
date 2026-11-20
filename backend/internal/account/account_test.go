package account

import (
	"net/http"
	"strconv"
	"testing"

	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/chrom9103/air-drop/backend/internal/testutil"
)

// newTestAPI は、本番と同じ設定とミドルウェア（testutil.NewHandlerAPI）で、同意済みの利用者として
// DELETE /v1/me を登録した API を作る。
// 認証・同意・OpenAPI の共通の確認は internal/server の endpoints_test.go が行うので、ここでは書かない（docs/backend.md）。
func newTestAPI(t *testing.T, users UserDeleter) humatest.TestAPI {
	t.Helper()
	api := testutil.NewHandlerAPI(t, testutil.FixedProfile(testutil.AgreedProfile()))
	New(users).Register(api)
	return api
}

// TestOpenAPI_NoContent は、成功時のレスポンスが仮の 204 No Content（本文なし）で OpenAPI に載ることを確かめる。
func TestOpenAPI_NoContent(t *testing.T) {
	op := newTestAPI(t, nil).OpenAPI().Paths["/v1/me"].Delete
	if op == nil {
		t.Fatal("OpenAPI has no DELETE /v1/me")
	}
	if op.OperationID != "delete-me" {
		t.Errorf("operationId = %q, want %q", op.OperationID, "delete-me")
	}
	resp, ok := op.Responses[strconv.Itoa(http.StatusNoContent)]
	if !ok {
		t.Fatalf("responses has no %d", http.StatusNoContent)
	}
	if len(resp.Content) != 0 {
		t.Errorf("204 response has content %v, want none", resp.Content)
	}
}
