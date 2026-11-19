package auth

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"
	"github.com/google/uuid"
	"github.com/lestrrat-go/jwx/v3/jwa"
	"github.com/lestrrat-go/jwx/v3/jwk"
	"github.com/lestrrat-go/jwx/v3/jwt"

	"github.com/chrom9103/air-drop/backend/internal/profile"
	// 401 に code を付ける huma.NewError の差し替え（init）を、本番と同じく効かせる
	_ "github.com/chrom9103/air-drop/backend/internal/problem"
)

const testIssuer = "https://example.supabase.co/auth/v1"

// newSigningKey は、テスト用の ES256 の秘密鍵を作る。本番の Supabase と同じ方式。
func newSigningKey(t *testing.T) jwk.Key {
	t.Helper()
	raw, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	key, err := jwk.Import(raw)
	if err != nil {
		t.Fatal(err)
	}
	if err := key.Set(jwk.KeyIDKey, "test-key"); err != nil {
		t.Fatal(err)
	}
	if err := key.Set(jwk.AlgorithmKey, jwa.ES256()); err != nil {
		t.Fatal(err)
	}
	return key
}

// publicKeySet は、秘密鍵から公開鍵だけの JWKS を作る。本番で Supabase から取得するものの代わり。
func publicKeySet(t *testing.T, key jwk.Key) jwk.Set {
	t.Helper()
	pub, err := jwk.PublicKeyOf(key)
	if err != nil {
		t.Fatal(err)
	}
	set := jwk.NewSet()
	if err := set.AddKey(pub); err != nil {
		t.Fatal(err)
	}
	return set
}

// claims は、トークンに入れる中身。各テストで一部だけ変えて使う。
type claims struct {
	issuer   string
	audience string
	subject  string
	expires  time.Time
}

func validClaims(userID uuid.UUID) claims {
	return claims{
		issuer:   testIssuer,
		audience: "authenticated",
		subject:  userID.String(),
		expires:  time.Now().Add(time.Hour),
	}
}

// sign は、key で署名したトークンを作る。
func sign(t *testing.T, key jwk.Key, c claims) string {
	t.Helper()
	tok, err := jwt.NewBuilder().
		Issuer(c.issuer).
		Audience([]string{c.audience}).
		Subject(c.subject).
		IssuedAt(time.Now()).
		Expiration(c.expires).
		Build()
	if err != nil {
		t.Fatal(err)
	}
	signed, err := jwt.Sign(tok, jwt.WithKey(jwa.ES256(), key))
	if err != nil {
		t.Fatal(err)
	}
	return string(signed)
}

type meOutput struct {
	Body struct {
		UserID string `json:"user_id"`
	}
}

// newTestAPI は、認証が要る /me と、要らない /open を持つ API を作る。
func newTestAPI(t *testing.T, v Verifier, profiles ProfileEnsurer) humatest.TestAPI {
	t.Helper()
	_, api := humatest.New(t)
	api.UseMiddleware(Authenticate(api, v))
	api.UseMiddleware(Authorize(api, profiles))
	huma.Register(api, huma.Operation{
		OperationID: "get-me",
		Method:      http.MethodGet,
		Path:        "/me",
		Security:    []map[string][]string{{SchemeName: {}}},
	}, func(ctx context.Context, _ *struct{}) (*meOutput, error) {
		id, ok := UserID(ctx)
		if !ok {
			t.Error("UserID is not set in a protected handler")
		}
		out := &meOutput{}
		out.Body.UserID = id.String()
		return out, nil
	})

	huma.Register(api, Require(huma.Operation{
		OperationID: "get-agreed",
		Method:      http.MethodGet,
		Path:        "/agreed",
	}, Agreed), func(ctx context.Context, _ *struct{}) (*meOutput, error) {
		p, ok := ProfileFrom(ctx)
		if !ok || !p.Agreed() {
			t.Error("an agreed profile is not set in a handler that requires Agreed")
		}
		out := &meOutput{}
		out.Body.UserID = p.ID.String()
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "get-open",
		Method:      http.MethodGet,
		Path:        "/open",
	}, func(ctx context.Context, _ *struct{}) (*struct{}, error) {
		if _, ok := UserID(ctx); ok {
			t.Error("UserID is set in a handler without security")
		}
		if _, ok := ProfileFrom(ctx); ok {
			t.Error("profile is set in a handler without security")
		}
		return nil, nil
	})
	return api
}

// noopProfiles は、何もしない ProfileEnsurer。トークンの検証だけを確かめるテストで使う。
var noopProfiles = ProfileEnsurerFunc(func(context.Context, uuid.UUID) (profile.Profile, error) { return profile.Profile{}, nil })

// TestMiddleware_ValidToken は、正しいトークンなら処理に進み、利用者IDを取り出せることを確かめる。
func TestMiddleware_ValidToken(t *testing.T) {
	key := newSigningKey(t)
	api := newTestAPI(t, NewVerifierWithKeys(publicKeySet(t, key), testIssuer), noopProfiles)
	userID := uuid.New()

	resp := api.Get("/me", "Authorization: Bearer "+sign(t, key, validClaims(userID)))

	if resp.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d: %s", resp.Code, http.StatusOK, resp.Body.String())
	}
	var body struct {
		UserID string `json:"user_id"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.UserID != userID.String() {
		t.Errorf("user_id = %q, want %q", body.UserID, userID)
	}
}

// TestMiddleware_Rejects は、不正なトークンを 401 と code=unauthorized で断ることを確かめる。
func TestMiddleware_Rejects(t *testing.T) {
	key := newSigningKey(t)
	otherKey := newSigningKey(t) // 同じ kid でも、鍵そのものが違う
	userID := uuid.New()

	tests := []struct {
		name   string
		header string
	}{
		{"ヘッダーがない", ""},
		{"Bearer ではない", "Authorization: Basic abc"},
		{"トークンが空", "Authorization: Bearer "},
		{"形式が壊れている", "Authorization: Bearer not-a-jwt"},
		{"別の鍵で署名", "Authorization: Bearer " + sign(t, otherKey, validClaims(userID))},
		{"期限切れ", "Authorization: Bearer " + sign(t, key, func() claims {
			c := validClaims(userID)
			c.expires = time.Now().Add(-time.Hour)
			return c
		}())},
		{"発行元が違う", "Authorization: Bearer " + sign(t, key, func() claims {
			c := validClaims(userID)
			c.issuer = "https://other.supabase.co/auth/v1"
			return c
		}())},
		{"宛先が違う", "Authorization: Bearer " + sign(t, key, func() claims {
			c := validClaims(userID)
			c.audience = "anon"
			return c
		}())},
		{"sub が UUID でない", "Authorization: Bearer " + sign(t, key, func() claims {
			c := validClaims(userID)
			c.subject = "not-a-uuid"
			return c
		}())},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			api := newTestAPI(t, NewVerifierWithKeys(publicKeySet(t, key), testIssuer), noopProfiles)
			var args []any
			if tt.header != "" {
				args = append(args, tt.header)
			}

			resp := api.Get("/me", args...)

			if resp.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want %d", resp.Code, http.StatusUnauthorized)
			}
			var body struct {
				Code string `json:"code"`
			}
			if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body.Code != "unauthorized" {
				t.Errorf("code = %q, want %q", body.Code, "unauthorized")
			}
		})
	}
}

// TestMiddleware_SkipsOperationsWithoutSecurity は、認証を宣言していないエンドポイントでは
// トークンを確かめず、そのまま通すことを確かめる。
func TestMiddleware_SkipsOperationsWithoutSecurity(t *testing.T) {
	called := false
	v := VerifierFunc(func(context.Context, string) (uuid.UUID, error) {
		called = true
		return uuid.Nil, ErrInvalidToken
	})
	api := newTestAPI(t, v, noopProfiles)
	resp := api.Get("/open")

	if resp.Code != http.StatusNoContent && resp.Code != http.StatusOK {
		t.Fatalf("status = %d, want 2xx", resp.Code)
	}
	if called {
		t.Error("verifier was called for an operation without security")
	}
}

// TestMiddleware_EnsuresProfile は、認証に成功したら、その利用者の ID で profiles の行を用意することを確かめる。
func TestMiddleware_EnsuresProfile(t *testing.T) {
	key := newSigningKey(t)
	userID := uuid.New()
	var got uuid.UUID
	profiles := ProfileEnsurerFunc(func(_ context.Context, id uuid.UUID) (profile.Profile, error) {
		got = id
		return profile.Profile{ID: id}, nil
	})
	api := newTestAPI(t, NewVerifierWithKeys(publicKeySet(t, key), testIssuer), profiles)

	resp := api.Get("/me", "Authorization: Bearer "+sign(t, key, validClaims(userID)))

	if resp.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.Code, http.StatusOK)
	}
	if got != userID {
		t.Errorf("EnsureProfile called with %v, want %v", got, userID)
	}
}

// TestMiddleware_ProfileErrors は、profiles の行を用意できないときの応答を確かめる。
func TestMiddleware_ProfileErrors(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{"auth.users にいない（削除した直後など）", profile.ErrNotFound, http.StatusUnauthorized, "unauthorized"},
		{"DB のエラー", errors.New("connection refused"), http.StatusInternalServerError, "internal_error"},
		{"DB の呼び出しが期限を過ぎた", context.DeadlineExceeded, http.StatusInternalServerError, "internal_error"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			key := newSigningKey(t)
			profiles := ProfileEnsurerFunc(func(context.Context, uuid.UUID) (profile.Profile, error) { return profile.Profile{}, tt.err })
			api := newTestAPI(t, NewVerifierWithKeys(publicKeySet(t, key), testIssuer), profiles)

			resp := api.Get("/me", "Authorization: Bearer "+sign(t, key, validClaims(uuid.New())))

			if resp.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", resp.Code, tt.wantStatus)
			}
			var body struct {
				Code   string `json:"code"`
				Detail string `json:"detail"`
			}
			if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body.Code != tt.wantCode {
				t.Errorf("code = %q, want %q", body.Code, tt.wantCode)
			}
			// DB のエラーの文言を利用者に返さない
			if strings.Contains(body.Detail, "connection refused") {
				t.Errorf("detail %q leaks the database error", body.Detail)
			}
		})
	}
}

// TestMiddleware_PutsProfileInContext は、用意した profiles の行を context に入れることを確かめる。
func TestMiddleware_PutsProfileInContext(t *testing.T) {
	key := newSigningKey(t)
	userID := uuid.New()
	agreedAt := time.Now()
	profiles := ProfileEnsurerFunc(func(_ context.Context, id uuid.UUID) (profile.Profile, error) {
		return profile.Profile{ID: id, Role: profile.RoleUser, GuidelinesAgreedAt: &agreedAt}, nil
	})
	api := newTestAPI(t, NewVerifierWithKeys(publicKeySet(t, key), testIssuer), profiles)

	resp := api.Get("/agreed", "Authorization: Bearer "+sign(t, key, validClaims(userID)))

	if resp.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d: %s", resp.Code, http.StatusOK, resp.Body.String())
	}
	var body struct {
		UserID string `json:"user_id"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.UserID != userID.String() {
		t.Errorf("profile id in context = %q, want %q", body.UserID, userID)
	}
}

// TestMiddleware_RequiresAgreement は、認可の条件が Agreed のエンドポイントで、
// ガイドラインに未同意の利用者を 403 guidelines_required で断り、Authenticated のエンドポイントでは通すことを確かめる。
func TestMiddleware_RequiresAgreement(t *testing.T) {
	key := newSigningKey(t)
	called := false
	profiles := ProfileEnsurerFunc(func(_ context.Context, id uuid.UUID) (profile.Profile, error) {
		return profile.Profile{ID: id, Role: profile.RoleUser}, nil // 未同意
	})
	api := newTestAPI(t, NewVerifierWithKeys(publicKeySet(t, key), testIssuer), profiles)
	huma.Register(api, Require(huma.Operation{
		OperationID: "get-authenticated",
		Method:      http.MethodGet,
		Path:        "/authenticated",
	}, Authenticated), func(context.Context, *struct{}) (*struct{}, error) {
		called = true
		return nil, nil
	})
	header := "Authorization: Bearer " + sign(t, key, validClaims(uuid.New()))

	resp := api.Get("/agreed", header)
	if resp.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", resp.Code, http.StatusForbidden)
	}
	if ct := resp.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Errorf("Content-Type = %q, want application/problem+json", ct)
	}
	var body struct {
		Status int    `json:"status"`
		Code   string `json:"code"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Status != http.StatusForbidden || body.Code != "guidelines_required" {
		t.Errorf("body = %+v, want status 403 and code guidelines_required", body)
	}

	if resp := api.Get("/authenticated", header); resp.Code < 200 || resp.Code > 299 {
		t.Errorf("Authenticated: status = %d, want 2xx", resp.Code)
	}
	if !called {
		t.Error("Authenticated handler was not called for a user who has not agreed")
	}
}

// TestRequire は、Require が Security を宣言し、もとの Metadata を書き換えずに認可の条件を足すことを確かめる。
func TestRequire(t *testing.T) {
	original := map[string]any{"other": 1}
	op := Require(huma.Operation{Metadata: original}, Agreed)

	if !requiresAuth(&op) {
		t.Error("Require did not declare the bearer security")
	}
	if got := requirement(&op); got != Agreed {
		t.Errorf("requirement = %v, want Agreed", got)
	}
	if op.Metadata["other"] != 1 {
		t.Error("Require dropped existing metadata")
	}
	if _, ok := original[requirementMetadataKey]; ok {
		t.Error("Require modified the caller's metadata map")
	}
	// Security だけを宣言したものは Authenticated
	if got := requirement(&huma.Operation{Security: op.Security}); got != Authenticated {
		t.Errorf("requirement without Require = %v, want Authenticated", got)
	}
	if got := requirement(ptr(Require(huma.Operation{}, Authenticated))); got != Authenticated {
		t.Errorf("Require(Authenticated) = %v, want Authenticated", got)
	}
}

// TestRequire_DeclaresErrors は、Require が、ミドルウェアの返しうるエラーのステータスを op.Errors に足すことを確かめる。
// 401 と 429 はどれにも、403 は Authenticated より上の条件にだけ足す。呼ぶ側のステータスは残し、重ねて足さない。
func TestRequire_DeclaresErrors(t *testing.T) {
	tests := []struct {
		name string
		errs []int
		req  Requirement
		want []int
	}{
		{"Authenticated", nil, Authenticated, []int{http.StatusUnauthorized, http.StatusTooManyRequests}},
		{"Agreed", nil, Agreed, []int{http.StatusUnauthorized, http.StatusTooManyRequests, http.StatusForbidden}},
		{
			"keeps the caller's statuses", []int{http.StatusBadRequest, http.StatusUnauthorized}, Agreed,
			[]int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusTooManyRequests, http.StatusForbidden},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			original := slices.Clone(tt.errs)
			op := Require(huma.Operation{Errors: tt.errs}, tt.req)
			if !slices.Equal(op.Errors, tt.want) {
				t.Errorf("Errors = %v, want %v", op.Errors, tt.want)
			}
			if !slices.Equal(tt.errs, original) {
				t.Errorf("Require modified the caller's Errors: %v", tt.errs)
			}
		})
	}
}

// TestRequire_CombinesIndependently は、条件をビットで組み合わせられ、Authenticated より上の条件には
// Agreed が足されることを確かめる（docs/api/README.md §2：Poster と Active は独立した条件）。
// Poster・Active はまだないので、Agreed と別のビットで確かめる。
func TestRequire_CombinesIndependently(t *testing.T) {
	const other Requirement = 1 << 8
	got := requirement(ptr(Require(huma.Operation{}, other)))
	if got&Agreed == 0 {
		t.Errorf("requirement = %b, want Agreed to be included", got)
	}
	if got&other == 0 {
		t.Errorf("requirement = %b, want the given condition to be kept", got)
	}
}

// TestAuthorize_WithoutAuthenticate は、Authenticate を前に付けずに Authorize だけを使ったとき、
// 認証を飛ばしてハンドラーを呼ばずに 500 にすることを確かめる。
func TestAuthorize_WithoutAuthenticate(t *testing.T) {
	_, api := humatest.New(t)
	api.UseMiddleware(Authorize(api, ProfileEnsurerFunc(func(context.Context, uuid.UUID) (profile.Profile, error) {
		t.Error("EnsureProfile was called without a user id")
		return profile.Profile{}, nil
	})))
	huma.Register(api, Require(huma.Operation{
		OperationID: "get-me",
		Method:      http.MethodGet,
		Path:        "/me",
	}, Authenticated), func(context.Context, *struct{}) (*struct{}, error) {
		t.Error("handler was called without authentication")
		return nil, nil
	})

	if resp := api.Get("/me"); resp.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", resp.Code, http.StatusInternalServerError)
	}
}

func ptr[T any](v T) *T { return &v }

// TestRules は、認可の条件ごとに、満たさないときのエラーが 403 で、条件が重ならないことを確かめる。
func TestRules(t *testing.T) {
	var seen Requirement
	for _, r := range rules {
		if r.req == Authenticated {
			t.Errorf("rule for %q has no requirement bit", r.code)
		}
		if seen&r.req != 0 {
			t.Errorf("requirement %b appears twice", r.req)
		}
		seen |= r.req
		if r.code.Status() != http.StatusForbidden {
			t.Errorf("rule %q: status = %d, want 403", r.code, r.code.Status())
		}
	}
}

// TestCurrentProfile は、認証のミドルウェアが入れた行を取り出せること、入っていなければ
// 文言を隠した 500 のエラーを返すことを確かめる。
func TestCurrentProfile(t *testing.T) {
	want := profile.Profile{ID: uuid.New(), Role: profile.RoleUser}
	got, err := CurrentProfile(context.WithValue(context.Background(), profileKey{}, want))
	if err != nil || got != want {
		t.Errorf("CurrentProfile = %+v, %v; want %+v, nil", got, err, want)
	}

	_, err = CurrentProfile(context.Background())
	var se huma.StatusError
	if !errors.As(err, &se) || se.GetStatus() != http.StatusInternalServerError {
		t.Fatalf("err = %v, want a 500 StatusError", err)
	}
	if strings.Contains(se.Error(), "context") {
		t.Errorf("error message = %q, want it hidden", se.Error())
	}
}
