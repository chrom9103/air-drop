package account

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2/humatest"
	"github.com/google/uuid"

	"github.com/chrom9103/air-drop/backend/internal/authadmin"
	"github.com/chrom9103/air-drop/backend/internal/problem"
	"github.com/chrom9103/air-drop/backend/internal/profile"
	"github.com/chrom9103/air-drop/backend/internal/testutil"
)

// newTestAPI は、本番と同じ設定とミドルウェア（testutil.NewHandlerAPI）で、同意済みの利用者として
// DELETE /v1/me を登録した API を作る。users が nil なら、ハンドラーを呼ばないテスト（OpenAPI）にだけ使う。
// 認証・同意・OpenAPI の共通の確認は internal/server の endpoints_test.go が行うので、ここでは書かない（docs/backend.md）。
func newTestAPI(t *testing.T, users UserDeleter) humatest.TestAPI {
	t.Helper()
	api := testutil.NewHandlerAPI(t, testutil.FixedProfile(testutil.AgreedProfile()))
	New(users).Register(api)
	return api
}

// TestOpenAPI_NoContent は、成功時のレスポンスが 204 No Content（本文なし）で OpenAPI に載ることを確かめる。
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

// fakeUsers は、Supabase Auth の利用者の削除の偽物。呼ばれた利用者 ID を覚え、err を返す。
type fakeUsers struct {
	deleted []uuid.UUID
	err     error
}

func (f *fakeUsers) DeleteUser(_ context.Context, id uuid.UUID) error {
	f.deleted = append(f.deleted, id)
	return f.err
}

// newTestAPIAs は、profile の利用者として DELETE /v1/me を登録した API を作る。
func newTestAPIAs(t *testing.T, p profile.Profile, users UserDeleter) humatest.TestAPI {
	t.Helper()
	api := testutil.NewHandlerAPI(t, testutil.FixedProfile(p))
	New(users).Register(api)
	return api
}

// 自分の利用者 ID で Supabase Auth から利用者を消し、204 で本文なしを返す。
// ガイドラインに未同意でも退会できる（#183）。
func TestDeleteMe(t *testing.T) {
	tests := []struct {
		name    string
		profile profile.Profile
	}{
		{"同意済み", testutil.AgreedProfile()},
		{"未同意", testutil.NewProfile()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			users := &fakeUsers{}
			me := uuid.New()
			rec := testutil.Send(t, newTestAPIAs(t, tt.profile, users), testutil.Request{
				Method: http.MethodDelete, Path: "/v1/me", UserID: me,
			})

			testutil.ExpectStatus(t, rec, http.StatusNoContent)
			if rec.Body.Len() != 0 {
				t.Errorf("body = %q, want 本文なし", rec.Body.String())
			}
			if len(users.deleted) != 1 || users.deleted[0] != me {
				t.Errorf("DeleteUser に渡した利用者 = %v, want [%v]", users.deleted, me)
			}
		})
	}
}

// Supabase Auth が「利用者がいない」と返したら 404 not_found（docs/api/v1/me.md）。
func TestDeleteMe_UserNotFound(t *testing.T) {
	users := &fakeUsers{err: authadmin.ErrUserNotFound}
	rec := testutil.Send(t, newTestAPI(t, users), testutil.Request{Method: http.MethodDelete, Path: "/v1/me"})
	testutil.ExpectProblem(t, rec, problem.NotFound)
}

// それ以外の失敗は 500 internal_error。ログに利用者 ID を出さない。
func TestDeleteMe_Failure(t *testing.T) {
	logs := testutil.CaptureProblemLogs(t)
	users := &fakeUsers{err: &authadmin.StatusError{Op: "delete user", Status: http.StatusBadGateway}}
	me := uuid.New()
	rec := testutil.Send(t, newTestAPI(t, users), testutil.Request{Method: http.MethodDelete, Path: "/v1/me", UserID: me})

	testutil.ExpectProblem(t, rec, problem.InternalError)
	if strings.Contains(logs.String(), me.String()) {
		t.Error("ログに利用者 ID が出ています")
	}
}

// TestOpenAPI_NotFound は、利用者がいないときの 404 が OpenAPI に載り、同意の 403 が載らない（未同意でも使える）ことを確かめる。
func TestOpenAPI_NotFound(t *testing.T) {
	op := newTestAPI(t, nil).OpenAPI().Paths["/v1/me"].Delete
	if _, ok := op.Responses[strconv.Itoa(http.StatusNotFound)]; !ok {
		t.Errorf("responses has no %d", http.StatusNotFound)
	}
	if _, ok := op.Responses[strconv.Itoa(http.StatusForbidden)]; ok {
		t.Errorf("responses has %d（未同意でも退会できるので、同意の 403 は返さない）", http.StatusForbidden)
	}
}
