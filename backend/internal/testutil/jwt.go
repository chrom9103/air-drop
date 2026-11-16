package testutil

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/lestrrat-go/jwx/v3/jwa"
	"github.com/lestrrat-go/jwx/v3/jwk"
	"github.com/lestrrat-go/jwx/v3/jwt"
)

// テスト用の JWT の既定値。Supabase Auth が発行するアクセストークンに合わせる。
const (
	// TokenAudience は、ログインした利用者のトークンの aud。
	TokenAudience = "authenticated"
	// TokenRole は、ログインした利用者のトークンの role。
	TokenRole = "authenticated"
	// jwksPath は、Supabase の JWKS のパス（<SUPABASE_URL>/auth/v1/.well-known/jwks.json）。
	jwksPath = "/auth/v1/.well-known/jwks.json"
	// testKeyID は、テスト用の鍵の kid。
	testKeyID = "airdrop-test-key"
	// tokenLifetime は、既定のトークンの有効期間。
	tokenLifetime = time.Hour
)

// Issuer は、テスト用の JWT を発行する。Supabase Auth の代わりに、
// テストの中で作った鍵（ES256）で署名し、その公開鍵を httptest のサーバーで JWKS として配る。
// 本物の Supabase には接続しない。
type Issuer struct {
	server     *httptest.Server
	privateKey jwk.Key
}

// NewIssuer は、鍵のペアを作り、JWKS を配るサーバーを起動する。サーバーはテストが終わると止まる。
// 別の Issuer で署名したトークンは、この Issuer の JWKS では検証できない（署名が違うトークンのテストに使う）。
func NewIssuer(t testing.TB) *Issuer {
	t.Helper()

	raw, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("testutil: generate key: %v", err)
	}
	privateKey, err := jwk.Import(raw)
	if err != nil {
		t.Fatalf("testutil: import key: %v", err)
	}
	if err := privateKey.Set(jwk.KeyIDKey, testKeyID); err != nil {
		t.Fatalf("testutil: set kid: %v", err)
	}
	if err := privateKey.Set(jwk.AlgorithmKey, jwa.ES256()); err != nil {
		t.Fatalf("testutil: set alg: %v", err)
	}

	publicKey, err := jwk.PublicKeyOf(privateKey)
	if err != nil {
		t.Fatalf("testutil: public key: %v", err)
	}
	set := jwk.NewSet()
	if err := set.AddKey(publicKey); err != nil {
		t.Fatalf("testutil: add key: %v", err)
	}
	body, err := json.Marshal(set)
	if err != nil {
		t.Fatalf("testutil: marshal jwks: %v", err)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET "+jwksPath, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(body)
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	return &Issuer{server: server, privateKey: privateKey}
}

// SupabaseURL は、SUPABASE_URL の代わりに使う URL を返す。JWKS はこの URL の /auth/v1/.well-known/jwks.json にある。
func (i *Issuer) SupabaseURL() string {
	return i.server.URL
}

// JWKSURL は、JWKS の URL を返す。
func (i *Issuer) JWKSURL() string {
	return i.server.URL + jwksPath
}

// Issuer は、トークンの iss（<SUPABASE_URL>/auth/v1）を返す。
func (i *Issuer) Issuer() string {
	return i.server.URL + "/auth/v1"
}

// Claims は、テスト用のトークンのクレーム。DefaultClaims で作り、確かめたい値だけ書き換える。
// 空の文字列やゼロ値の時刻のクレームは、トークンに含めない（クレームがないトークンのテストに使う）。
type Claims struct {
	Subject   string
	Issuer    string
	Audience  string
	Role      string
	IssuedAt  time.Time
	ExpiresAt time.Time
}

// DefaultClaims は、sub の利用者がログインしたときと同じ形のクレームを返す。有効期限は今から1時間後。
func (i *Issuer) DefaultClaims(sub string) Claims {
	now := time.Now()
	return Claims{
		Subject:   sub,
		Issuer:    i.Issuer(),
		Audience:  TokenAudience,
		Role:      TokenRole,
		IssuedAt:  now,
		ExpiresAt: now.Add(tokenLifetime),
	}
}

// Token は、クレームに署名した JWT を返す。
func (i *Issuer) Token(t testing.TB, c Claims) string {
	t.Helper()

	b := jwt.NewBuilder()
	if c.Subject != "" {
		b = b.Subject(c.Subject)
	}
	if c.Issuer != "" {
		b = b.Issuer(c.Issuer)
	}
	if c.Audience != "" {
		b = b.Audience([]string{c.Audience})
	}
	if c.Role != "" {
		b = b.Claim("role", c.Role)
	}
	if !c.IssuedAt.IsZero() {
		b = b.IssuedAt(c.IssuedAt)
	}
	if !c.ExpiresAt.IsZero() {
		b = b.Expiration(c.ExpiresAt)
	}
	tok, err := b.Build()
	if err != nil {
		t.Fatalf("testutil: build token: %v", err)
	}
	signed, err := jwt.Sign(tok, jwt.WithKey(jwa.ES256(), i.privateKey))
	if err != nil {
		t.Fatalf("testutil: sign token: %v", err)
	}
	return string(signed)
}

// Bearer は、sub の利用者の既定のトークンを Authorization ヘッダーの値（"Bearer <JWT>"）にして返す。
func (i *Issuer) Bearer(t testing.TB, sub string) string {
	t.Helper()
	return "Bearer " + i.Token(t, i.DefaultClaims(sub))
}
