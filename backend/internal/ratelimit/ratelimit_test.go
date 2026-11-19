package ratelimit

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"
	"github.com/google/uuid"

	"github.com/chrom9103/air-drop/backend/internal/auth"
	// problem の init で、Huma のエラーに code が付く
	_ "github.com/chrom9103/air-drop/backend/internal/problem"
)

const testLimit = 3

// newTestAPI は、認証が要る /me と、要らない /open を持ち、1分あたり testLimit 回の上限をかけた API を作る。
// トークンの値をそのまま利用者 ID として扱う verifier を使う。profiles の行は作らない。
func newTestAPI(t *testing.T) humatest.TestAPI {
	t.Helper()
	_, api := humatest.New(t)
	verifier := auth.VerifierFunc(func(_ context.Context, token string) (uuid.UUID, error) {
		return uuid.Parse(token)
	})
	// レート制限のテストでは profiles の行を作らない
	noProfiles := auth.ProfileEnsurerFunc(func(context.Context, uuid.UUID) (auth.Profile, error) { return auth.Profile{}, nil })
	api.UseMiddleware(auth.Middleware(api, verifier, noProfiles))
	api.UseMiddleware(Middleware(api, testLimit))

	huma.Register(api, huma.Operation{
		OperationID: "get-me",
		Method:      http.MethodGet,
		Path:        "/me",
		Security:    []map[string][]string{{auth.SchemeName: {}}},
	}, func(context.Context, *struct{}) (*struct{}, error) { return nil, nil })
	huma.Register(api, huma.Operation{
		OperationID: "get-open",
		Method:      http.MethodGet,
		Path:        "/open",
	}, func(context.Context, *struct{}) (*struct{}, error) { return nil, nil })
	return api
}

func bearer(id uuid.UUID) string { return "Authorization: Bearer " + id.String() }

// TestMiddleware_LimitsPerUser は、同じ利用者が上限を超えると 429・code=rate_limited・Retry-After を返すことを確かめる。
func TestMiddleware_LimitsPerUser(t *testing.T) {
	api := newTestAPI(t)
	user := uuid.New()

	for i := range testLimit {
		resp := api.Get("/me", bearer(user))
		if resp.Code != http.StatusNoContent {
			t.Fatalf("request %d: status = %d, want %d", i+1, resp.Code, http.StatusNoContent)
		}
		if got := resp.Header().Get("X-RateLimit-Limit"); got != "3" {
			t.Errorf("request %d: X-RateLimit-Limit = %q, want 3", i+1, got)
		}
	}

	resp := api.Get("/me", bearer(user))
	if resp.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want %d", resp.Code, http.StatusTooManyRequests)
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Code != "rate_limited" {
		t.Errorf("code = %q, want rate_limited", body.Code)
	}
	if got := resp.Header().Get("Retry-After"); got == "" {
		t.Error("Retry-After is empty")
	}
}

// TestMiddleware_CountsUsersSeparately は、ある利用者が上限に達しても、別の利用者は断らないことを確かめる。
func TestMiddleware_CountsUsersSeparately(t *testing.T) {
	api := newTestAPI(t)
	busy := uuid.New()
	for range testLimit + 1 {
		api.Get("/me", bearer(busy))
	}

	if resp := api.Get("/me", bearer(uuid.New())); resp.Code != http.StatusNoContent {
		t.Errorf("other user: status = %d, want %d", resp.Code, http.StatusNoContent)
	}
}

// TestMiddleware_SkipsOperationsWithoutSecurity は、認証のない操作を数えず、断らないことを確かめる。
func TestMiddleware_SkipsOperationsWithoutSecurity(t *testing.T) {
	api := newTestAPI(t)
	for i := range testLimit * 2 {
		resp := api.Get("/open")
		if resp.Code != http.StatusNoContent {
			t.Fatalf("request %d: status = %d, want %d", i+1, resp.Code, http.StatusNoContent)
		}
		if got := resp.Header().Get("X-RateLimit-Limit"); got != "" {
			t.Errorf("request %d: X-RateLimit-Limit = %q, want empty", i+1, got)
		}
	}
}
