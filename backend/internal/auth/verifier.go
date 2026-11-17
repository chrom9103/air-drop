// Package auth は、Supabase のアクセストークン（JWT）を確かめ、利用者IDを取り出す。
package auth

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/lestrrat-go/httprc/v3"
	"github.com/lestrrat-go/jwx/v3/jwk"
	"github.com/lestrrat-go/jwx/v3/jwt"
)

// ErrInvalidToken は、トークンが無効なときのエラー。理由は区別しない（攻撃者に手がかりを与えないため）。
var ErrInvalidToken = errors.New("invalid token")

// Verifier は、トークンを確かめて利用者IDを返す。
type Verifier interface {
	Verify(ctx context.Context, token string) (uuid.UUID, error)
}

// VerifierFunc は、関数を Verifier として使うための型。テストで偽物を作るのに使う。
type VerifierFunc func(ctx context.Context, token string) (uuid.UUID, error)

// Verify は f を呼ぶ。
func (f VerifierFunc) Verify(ctx context.Context, token string) (uuid.UUID, error) {
	return f(ctx, token)
}

// JWKSVerifier は、Supabase の JWKS（公開鍵の一覧）で署名を確かめる。
type JWKSVerifier struct {
	keys   jwk.Set
	issuer string
}

const (
	// fetchTimeout は、JWKS を取りに行く1回の通信の上限。定期更新のときにも効く。
	fetchTimeout = 10 * time.Second
	// registerTimeout は、起動時に最初の JWKS を取得し終えるまで待つ上限。
	// Supabase が応答しないときに、起動が止まったままにならないようにする。
	registerTimeout = 15 * time.Second
)

// NewJWKSVerifier は、supabaseURL の JWKS を取得し、定期的に更新するキャッシュを作る。
// ctx が終わるとキャッシュの更新も止まるので、サーバーが動いている間続く ctx を渡す。
// 最初の取得は registerTimeout で打ち切り、取得できなければエラーを返す。
func NewJWKSVerifier(ctx context.Context, supabaseURL string) (*JWKSVerifier, error) {
	jwksURL := supabaseURL + "/auth/v1/.well-known/jwks.json"
	cache, err := jwk.NewCache(ctx, httprc.NewClient(
		httprc.WithHTTPClient(&http.Client{Timeout: fetchTimeout}),
	))
	if err != nil {
		return nil, err
	}

	regCtx, cancel := context.WithTimeout(ctx, registerTimeout)
	defer cancel()
	if err := cache.Register(regCtx, jwksURL); err != nil {
		return nil, err
	}

	keys, err := cache.CachedSet(jwksURL)
	if err != nil {
		return nil, err
	}
	return NewVerifierWithKeys(keys, supabaseURL+"/auth/v1"), nil
}

// NewVerifierWithKeys は、決まった鍵で確かめる。テストで、自分で作った鍵を渡すのに使う。
func NewVerifierWithKeys(keys jwk.Set, issuer string) *JWKSVerifier {
	return &JWKSVerifier{keys: keys, issuer: issuer}
}

// Verify は、署名・有効期限・発行元・宛先を確かめ、sub（利用者ID）を返す。
func (v *JWKSVerifier) Verify(_ context.Context, token string) (uuid.UUID, error) {
	tok, err := jwt.ParseString(token,
		jwt.WithKeySet(v.keys),
		jwt.WithValidate(true),
		jwt.WithIssuer(v.issuer),
		jwt.WithAudience("authenticated"),
		jwt.WithAcceptableSkew(30*time.Second),
	)
	if err != nil {
		return uuid.Nil, ErrInvalidToken
	}
	sub, ok := tok.Subject()
	if !ok {
		return uuid.Nil, ErrInvalidToken
	}
	id, err := uuid.Parse(sub)
	if err != nil {
		return uuid.Nil, ErrInvalidToken
	}
	return id, nil
}
