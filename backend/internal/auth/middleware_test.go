package auth

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"
	"github.com/google/uuid"
	"github.com/lestrrat-go/jwx/v3/jwa"
	"github.com/lestrrat-go/jwx/v3/jwk"
	"github.com/lestrrat-go/jwx/v3/jwt"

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
func newTestAPI(t *testing.T, v Verifier) humatest.TestAPI {
	t.Helper()
	_, api := humatest.New(t)
	api.UseMiddleware(Middleware(api, v))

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

	huma.Register(api, huma.Operation{
		OperationID: "get-open",
		Method:      http.MethodGet,
		Path:        "/open",
	}, func(ctx context.Context, _ *struct{}) (*struct{}, error) {
		if _, ok := UserID(ctx); ok {
			t.Error("UserID is set in a handler without security")
		}
		return nil, nil
	})
	return api
}

// TestMiddleware_ValidToken は、正しいトークンなら処理に進み、利用者IDを取り出せることを確かめる。
func TestMiddleware_ValidToken(t *testing.T) {
	key := newSigningKey(t)
	api := newTestAPI(t, NewVerifierWithKeys(publicKeySet(t, key), testIssuer))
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
			api := newTestAPI(t, NewVerifierWithKeys(publicKeySet(t, key), testIssuer))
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
	api := newTestAPI(t, v)

	resp := api.Get("/open")

	if resp.Code != http.StatusNoContent && resp.Code != http.StatusOK {
		t.Fatalf("status = %d, want 2xx", resp.Code)
	}
	if called {
		t.Error("verifier was called for an operation without security")
	}
}
