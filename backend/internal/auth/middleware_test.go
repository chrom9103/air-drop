package auth

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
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

	"github.com/chrom9103/air-drop/backend/internal/problem"
	"github.com/chrom9103/air-drop/backend/internal/profile"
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

// newTestAPI は、認証が要る /me（Authenticated）と /agreed（Agreed）、要らない /open を持つ API を作る。
// ほかに、Agreed のビットを持たない条件の /other-bit と、Require を使わず Security だけを宣言した /bare も持つ。
// ミドルウェアは本番（server.New）と同じく problem.Middleware → Authenticate → Authorize の順に付ける
// （間のレート制限は internal/ratelimit で確かめる）。
func newTestAPI(t *testing.T, v Verifier, profiles ProfileEnsurer) humatest.TestAPI {
	t.Helper()
	config := huma.DefaultConfig("test", "1.0.0")
	problem.Configure(&config)
	_, api := humatest.New(t, config)
	api.UseMiddleware(problem.Middleware)
	api.UseMiddleware(Authenticate(api, v))
	api.UseMiddleware(Authorize(api, profiles))
	handler := func(ctx context.Context, _ *struct{}) (*meOutput, error) {
		id, ok := UserID(ctx)
		if !ok {
			t.Error("UserID is not set in a protected handler")
		}
		p, err := CurrentProfile(ctx)
		if err != nil {
			t.Errorf("CurrentProfile error = %v", err)
		}
		if p.ID != id {
			t.Errorf("CurrentProfile().ID = %v, want %v", p.ID, id)
		}
		out := &meOutput{}
		out.Body.UserID = id.String()
		return out, nil
	}
	huma.Register(api, Require(huma.Operation{
		OperationID: "get-me",
		Method:      http.MethodGet,
		Path:        "/me",
	}, Authenticated), handler)
	huma.Register(api, Require(huma.Operation{
		OperationID: "get-agreed",
		Method:      http.MethodGet,
		Path:        "/agreed",
	}, Agreed), handler)
	// 今後足す Poster などの条件の代わり。Agreed のビットを含めずに、まだ使っていないビットで作る
	huma.Register(api, Require(huma.Operation{
		OperationID: "get-other-bit",
		Method:      http.MethodGet,
		Path:        "/other-bit",
	}, Requirement(1<<10)), handler)
	huma.Register(api, Require(huma.Operation{
		OperationID: "get-admin",
		Method:      http.MethodGet,
		Path:        "/admin",
	}, Admin), handler)
	huma.Register(api, Require(huma.Operation{
		OperationID: "get-agreed-admin",
		Method:      http.MethodGet,
		Path:        "/agreed-admin",
	}, Agreed|Admin), handler)
	huma.Register(api, Require(huma.Operation{
		OperationID: "get-poster",
		Method:      http.MethodGet,
		Path:        "/poster",
	}, Poster), handler)
	huma.Register(api, Require(huma.Operation{
		OperationID: "get-agreed-poster",
		Method:      http.MethodGet,
		Path:        "/agreed-poster",
	}, Agreed|Poster), handler)
	huma.Register(api, huma.Operation{
		OperationID: "get-bare",
		Method:      http.MethodGet,
		Path:        "/bare",
		Security:    []map[string][]string{{SchemeName: {}}},
	}, handler)

	huma.Register(api, huma.Operation{
		OperationID: "get-open",
		Method:      http.MethodGet,
		Path:        "/open",
	}, func(ctx context.Context, _ *struct{}) (*struct{}, error) {
		if _, ok := UserID(ctx); ok {
			t.Error("UserID is set in a handler without security")
		}
		if _, err := CurrentProfile(ctx); err == nil {
			t.Error("CurrentProfile is set in a handler without security")
		}
		return nil, nil
	})
	return api
}

// profilesOf は、渡された利用者 ID の一般の利用者の行を返す ProfileEnsurer。agreed なら同意済みの行にする。
func profilesOf(agreed bool) ProfileEnsurerFunc {
	return profilesWithRole("user", agreed)
}

// profilesWithRole は、渡された利用者 ID の、role の行を返す ProfileEnsurer。agreed なら同意済みの行にする。
func profilesWithRole(role string, agreed bool) ProfileEnsurerFunc {
	return func(_ context.Context, id uuid.UUID) (profile.Profile, error) {
		p := profile.Profile{ID: id, Role: role}
		if agreed {
			at := time.Now()
			p.GuidelinesAgreedAt = &at
		}
		return p, nil
	}
}

// decodeError は、エラーのレスポンスの code と detail を読む。
func decodeError(t *testing.T, body []byte) (code, detail string) {
	t.Helper()
	var e struct {
		Code   string `json:"code"`
		Detail string `json:"detail"`
	}
	if err := json.Unmarshal(body, &e); err != nil {
		t.Fatalf("body is not JSON: %q", body)
	}
	return e.Code, e.Detail
}

// TestMiddleware_ValidToken は、正しいトークンなら処理に進み、利用者IDと profiles の行を取り出せることを確かめる。
func TestMiddleware_ValidToken(t *testing.T) {
	key := newSigningKey(t)
	api := newTestAPI(t, NewVerifierWithKeys(publicKeySet(t, key), testIssuer), profilesOf(false))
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

// TestMiddleware_Rejects は、不正なトークンを 401 と code=unauthorized で断り、profiles の行を用意しないことを確かめる。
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
			profiles := ProfileEnsurerFunc(func(context.Context, uuid.UUID) (profile.Profile, error) {
				t.Error("EnsureProfile was called for an invalid token")
				return profile.Profile{}, nil
			})
			api := newTestAPI(t, NewVerifierWithKeys(publicKeySet(t, key), testIssuer), profiles)
			var args []any
			if tt.header != "" {
				args = append(args, tt.header)
			}

			resp := api.Get("/me", args...)

			if resp.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want %d", resp.Code, http.StatusUnauthorized)
			}
			if code, _ := decodeError(t, resp.Body.Bytes()); code != "unauthorized" {
				t.Errorf("code = %q, want %q", code, "unauthorized")
			}
		})
	}
}

// TestMiddleware_SkipsOperationsWithoutSecurity は、認証を宣言していないエンドポイントでは
// トークンを確かめず、profiles の行も用意せず、そのまま通すことを確かめる。
func TestMiddleware_SkipsOperationsWithoutSecurity(t *testing.T) {
	called := false
	v := VerifierFunc(func(context.Context, string) (uuid.UUID, error) {
		called = true
		return uuid.Nil, ErrInvalidToken
	})
	profiles := ProfileEnsurerFunc(func(context.Context, uuid.UUID) (profile.Profile, error) {
		called = true
		return profile.Profile{}, nil
	})
	api := newTestAPI(t, v, profiles)
	resp := api.Get("/open")

	if resp.Code != http.StatusNoContent && resp.Code != http.StatusOK {
		t.Fatalf("status = %d, want 2xx", resp.Code)
	}
	if called {
		t.Error("verifier or profile ensurer was called for an operation without security")
	}
}

// TestMiddleware_EnsuresProfile は、認証に成功したら、その利用者の ID で profiles の行を用意することを確かめる。
func TestMiddleware_EnsuresProfile(t *testing.T) {
	key := newSigningKey(t)
	userID := uuid.New()
	var got uuid.UUID
	profiles := ProfileEnsurerFunc(func(ctx context.Context, id uuid.UUID) (profile.Profile, error) {
		got = id
		return profilesOf(false)(ctx, id)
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

// TestMiddleware_Requirement は、認可の条件ごとに、同意の有無で通すか断るかを確かめる。
func TestMiddleware_Requirement(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		agreed     bool
		wantStatus int
		wantCode   string
	}{
		{"Authenticated は未同意でも通す", "/me", false, http.StatusOK, ""},
		{"Agreed は同意済みなら通す", "/agreed", true, http.StatusOK, ""},
		{"Agreed は未同意なら 403 guidelines_required", "/agreed", false, http.StatusForbidden, "guidelines_required"},
		{"Agreed のビットがない条件も同意済みなら通す", "/other-bit", true, http.StatusOK, ""},
		{"Agreed のビットがない条件も未同意なら 403 guidelines_required", "/other-bit", false, http.StatusForbidden, "guidelines_required"},
		{"Require を使わない操作は同意済みなら通す", "/bare", true, http.StatusOK, ""},
		{"Require を使わない操作は未同意なら 403 guidelines_required", "/bare", false, http.StatusForbidden, "guidelines_required"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			key := newSigningKey(t)
			api := newTestAPI(t, NewVerifierWithKeys(publicKeySet(t, key), testIssuer), profilesOf(tt.agreed))

			resp := api.Get(tt.path, "Authorization: Bearer "+sign(t, key, validClaims(uuid.New())))

			if resp.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d: %s", resp.Code, tt.wantStatus, resp.Body.String())
			}
			if tt.wantCode != "" {
				if code, _ := decodeError(t, resp.Body.Bytes()); code != tt.wantCode {
					t.Errorf("code = %q, want %q", code, tt.wantCode)
				}
			}
		})
	}
}

// TestMiddleware_Admin は、管理者の条件（Admin）を付けた操作で、同意済みの管理者だけを通すことを確かめる（BE-14）。
// 同意を先に確かめるので、未同意なら管理者かどうかにかかわらず 403 guidelines_required、
// 同意済みの一般の利用者は 403 forbidden。Agreed と組み合わせても同じになる。
func TestMiddleware_Admin(t *testing.T) {
	tests := []struct {
		name       string
		role       string
		agreed     bool
		wantStatus int
		wantCode   string
	}{
		{"同意済みの管理者は通す", profile.RoleAdmin, true, http.StatusOK, ""},
		{"同意済みの一般の利用者は 403 forbidden", "user", true, http.StatusForbidden, "forbidden"},
		{"未同意の管理者は 403 guidelines_required", profile.RoleAdmin, false, http.StatusForbidden, "guidelines_required"},
		{"未同意の一般の利用者は 403 guidelines_required", "user", false, http.StatusForbidden, "guidelines_required"},
	}
	for _, path := range []string{"/admin", "/agreed-admin"} {
		for _, tt := range tests {
			t.Run(path+"/"+tt.name, func(t *testing.T) {
				key := newSigningKey(t)
				api := newTestAPI(t, NewVerifierWithKeys(publicKeySet(t, key), testIssuer), profilesWithRole(tt.role, tt.agreed))

				resp := api.Get(path, "Authorization: Bearer "+sign(t, key, validClaims(uuid.New())))

				if resp.Code != tt.wantStatus {
					t.Fatalf("status = %d, want %d: %s", resp.Code, tt.wantStatus, resp.Body.String())
				}
				if tt.wantCode != "" {
					if code, _ := decodeError(t, resp.Body.Bytes()); code != tt.wantCode {
						t.Errorf("code = %q, want %q", code, tt.wantCode)
					}
				}
			})
		}
	}
}

// TestMiddleware_AdminOnlyWhereRequired は、管理者でも、管理者の条件のない操作はふつうに通り、
// 管理者の条件を付けていない操作に、一般の利用者が 403 forbidden にならないことを確かめる。
func TestMiddleware_AdminOnlyWhereRequired(t *testing.T) {
	for _, role := range []string{"user", profile.RoleAdmin} {
		for _, path := range []string{"/me", "/agreed", "/bare"} {
			t.Run(role+path, func(t *testing.T) {
				key := newSigningKey(t)
				api := newTestAPI(t, NewVerifierWithKeys(publicKeySet(t, key), testIssuer), profilesWithRole(role, true))

				resp := api.Get(path, "Authorization: Bearer "+sign(t, key, validClaims(uuid.New())))

				if resp.Code != http.StatusOK {
					t.Errorf("status = %d, want %d: %s", resp.Code, http.StatusOK, resp.Body.String())
				}
			})
		}
	}
}

// TestMiddleware_Poster は、投稿の条件（Poster）を付けた操作で、同意済みでニックネームのある利用者だけを通すことを確かめる（API-03）。
// 同意を先に確かめるので、未同意ならニックネームの有無にかかわらず 403 guidelines_required、
// 同意済みでニックネームがなければ 403 nickname_required。Agreed と組み合わせても同じになる。
func TestMiddleware_Poster(t *testing.T) {
	tests := []struct {
		name       string
		agreed     bool
		nickname   bool
		wantStatus int
		wantCode   string
	}{
		{"同意済みでニックネームがあれば通す", true, true, http.StatusOK, ""},
		{"同意済みでニックネームがなければ 403 nickname_required", true, false, http.StatusForbidden, "nickname_required"},
		{"未同意でニックネームがあれば 403 guidelines_required", false, true, http.StatusForbidden, "guidelines_required"},
		{"未同意でニックネームがなければ 403 guidelines_required", false, false, http.StatusForbidden, "guidelines_required"},
	}
	for _, path := range []string{"/poster", "/agreed-poster"} {
		for _, tt := range tests {
			t.Run(path+"/"+tt.name, func(t *testing.T) {
				key := newSigningKey(t)
				profiles := ProfileEnsurerFunc(func(ctx context.Context, id uuid.UUID) (profile.Profile, error) {
					p, err := profilesWithRole("user", tt.agreed)(ctx, id)
					if tt.nickname {
						nickname := "テスト"
						p.Nickname = &nickname
					}
					return p, err
				})
				api := newTestAPI(t, NewVerifierWithKeys(publicKeySet(t, key), testIssuer), profiles)

				resp := api.Get(path, "Authorization: Bearer "+sign(t, key, validClaims(uuid.New())))

				if resp.Code != tt.wantStatus {
					t.Fatalf("status = %d, want %d: %s", resp.Code, tt.wantStatus, resp.Body.String())
				}
				if tt.wantCode != "" {
					if code, _ := decodeError(t, resp.Body.Bytes()); code != tt.wantCode {
						t.Errorf("code = %q, want %q", code, tt.wantCode)
					}
				}
			})
		}
	}
}

// TestMiddleware_PosterOnlyWhereRequired は、ニックネームがなくても、投稿の条件のない操作はふつうに通ることを確かめる。
func TestMiddleware_PosterOnlyWhereRequired(t *testing.T) {
	for _, path := range []string{"/me", "/agreed", "/bare"} {
		t.Run(path, func(t *testing.T) {
			key := newSigningKey(t)
			api := newTestAPI(t, NewVerifierWithKeys(publicKeySet(t, key), testIssuer), profilesWithRole("user", true))

			resp := api.Get(path, "Authorization: Bearer "+sign(t, key, validClaims(uuid.New())))

			if resp.Code != http.StatusOK {
				t.Errorf("status = %d, want %d: %s", resp.Code, http.StatusOK, resp.Body.String())
			}
		})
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
		{"利用者がいない（削除した直後など）", profile.ErrNotFound, http.StatusUnauthorized, "unauthorized"},
		{"DB のエラー", errors.New("connection refused"), http.StatusInternalServerError, "internal_error"},
		{"DB の呼び出しが期限を過ぎた", context.DeadlineExceeded, http.StatusInternalServerError, "internal_error"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			key := newSigningKey(t)
			profiles := ProfileEnsurerFunc(func(context.Context, uuid.UUID) (profile.Profile, error) {
				return profile.Profile{}, tt.err
			})
			api := newTestAPI(t, NewVerifierWithKeys(publicKeySet(t, key), testIssuer), profiles)

			resp := api.Get("/me", "Authorization: Bearer "+sign(t, key, validClaims(uuid.New())))

			if resp.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", resp.Code, tt.wantStatus)
			}
			code, detail := decodeError(t, resp.Body.Bytes())
			if code != tt.wantCode {
				t.Errorf("code = %q, want %q", code, tt.wantCode)
			}
			// DB のエラーの文言を利用者に返さない
			if strings.Contains(detail, "connection refused") {
				t.Errorf("detail %q leaks the database error", detail)
			}
		})
	}
}

// TestMiddleware_ClientCanceled は、profiles の行を読んでいる間にクライアントが切断したら、
// 500 にせず（5xx として記録せず）、499 で終えることを確かめる。
func TestMiddleware_ClientCanceled(t *testing.T) {
	var logs bytes.Buffer
	problem.SetLogger(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { problem.SetLogger(slog.New(slog.DiscardHandler)) })
	key := newSigningKey(t)
	reqCtx, cancel := context.WithCancel(context.Background())
	profiles := ProfileEnsurerFunc(func(ctx context.Context, _ uuid.UUID) (profile.Profile, error) {
		cancel() // 読んでいる間に切断された
		<-ctx.Done()
		return profile.Profile{}, ctx.Err()
	})
	api := newTestAPI(t, NewVerifierWithKeys(publicKeySet(t, key), testIssuer), profiles)

	req := httptest.NewRequestWithContext(reqCtx, http.MethodGet, "/me", nil)
	req.Header.Set("Authorization", "Bearer "+sign(t, key, validClaims(uuid.New())))
	resp := httptest.NewRecorder()
	api.Adapter().ServeHTTP(resp, req)

	if resp.Code != problem.StatusClientClosedRequest {
		t.Errorf("status = %d, want %d", resp.Code, problem.StatusClientClosedRequest)
	}
	if strings.Contains(logs.String(), `"msg":"error response"`) {
		t.Errorf("client cancel is logged as a server error: %s", logs.String())
	}
}

// TestAuthorize_WithoutAuthenticate は、Authenticate を付けずに Authorize だけを付けたら、
// 認証を飛ばさずに 500 で止めることを確かめる。
func TestAuthorize_WithoutAuthenticate(t *testing.T) {
	_, api := humatest.New(t)
	api.UseMiddleware(Authorize(api, profilesOf(true)))
	huma.Register(api, Require(huma.Operation{
		OperationID: "get-me",
		Method:      http.MethodGet,
		Path:        "/me",
	}, Agreed), func(context.Context, *struct{}) (*struct{}, error) {
		t.Error("handler must not be called")
		return nil, nil
	})

	resp := api.Get("/me")

	if resp.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", resp.Code, http.StatusInternalServerError)
	}
}

// TestRequire は、Require が Security と、ミドルウェアが返しうるエラーのステータスを op に付け、
// 呼ぶ側の op.Errors・op.Metadata を書き換えないことを確かめる。
func TestRequire(t *testing.T) {
	errs := []int{http.StatusBadRequest}
	metadata := map[string]any{"other": 1}
	base := huma.Operation{Errors: errs, Metadata: metadata}

	tests := []struct {
		name string
		req  Requirement
		want []int
	}{
		{"Authenticated", Authenticated, []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusTooManyRequests}},
		{"Agreed", Agreed, []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusTooManyRequests, http.StatusForbidden}},
		{"Admin", Admin, []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusTooManyRequests, http.StatusForbidden}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			op := Require(base, tt.req)

			if !requiresAuth(&op) {
				t.Error("Security does not declare bearer")
			}
			if !slices.Equal(op.Errors, tt.want) {
				t.Errorf("Errors = %v, want %v", op.Errors, tt.want)
			}
			if got := requirement(&op); got != tt.req {
				t.Errorf("requirement = %v, want %v", got, tt.req)
			}
			if op.Metadata["other"] != 1 {
				t.Error("Require dropped existing metadata")
			}
		})
	}
	if len(errs) != 1 || len(metadata) != 1 {
		t.Errorf("Require modified the caller's Errors %v or Metadata %v", errs, metadata)
	}
}

// TestRequirementOf は、共通の確認で使う RequiresAuth と RequirementOf が、Authorize と同じ判断を返すことを確かめる。
// Require を付けずに Security だけを宣言した操作は、付け忘れでも同意の確認を飛ばさないよう Agreed になる。
func TestRequirementOf(t *testing.T) {
	securityOnly := huma.Operation{Security: []map[string][]string{{SchemeName: {}}}}
	tests := []struct {
		name     string
		op       huma.Operation
		wantAuth bool
		wantReq  Requirement
	}{
		{"Require(Authenticated)", Require(huma.Operation{}, Authenticated), true, Authenticated},
		{"Require(Agreed)", Require(huma.Operation{}, Agreed), true, Agreed},
		{"Security だけ", securityOnly, true, Agreed},
		{"認証なし", huma.Operation{}, false, Agreed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := RequiresAuth(&tt.op); got != tt.wantAuth {
				t.Errorf("RequiresAuth = %v, want %v", got, tt.wantAuth)
			}
			if got := RequirementOf(&tt.op); got != tt.wantReq {
				t.Errorf("RequirementOf = %v, want %v", got, tt.wantReq)
			}
		})
	}
}
