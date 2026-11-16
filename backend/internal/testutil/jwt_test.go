package testutil_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/lestrrat-go/jwx/v3/jwk"
	"github.com/lestrrat-go/jwx/v3/jwt"

	"github.com/chrom9103/air-drop/backend/internal/testutil"
)

// テスト用の利用者 ID。実在の利用者ではない。
const testSubject = "00000000-0000-4000-8000-000000000001"

// fetchKeySet は、Issuer の JWKS を HTTP で取得する（BE-04 の検証と同じ取り方）。
func fetchKeySet(t *testing.T, issuer *testutil.Issuer) jwk.Set {
	t.Helper()
	set, err := jwk.Fetch(context.Background(), issuer.JWKSURL())
	if err != nil {
		t.Fatalf("jwk.Fetch() error = %v", err)
	}
	return set
}

func parse(set jwk.Set, issuer *testutil.Issuer, token string) (jwt.Token, error) {
	return jwt.ParseString(token,
		jwt.WithKeySet(set),
		jwt.WithValidate(true),
		jwt.WithIssuer(issuer.Issuer()),
		jwt.WithAudience(testutil.TokenAudience),
	)
}

func TestIssuer_DefaultTokenVerifiesWithJWKS(t *testing.T) {
	issuer := testutil.NewIssuer(t)
	set := fetchKeySet(t, issuer)

	tok, err := parse(set, issuer, issuer.Token(t, issuer.DefaultClaims(testSubject)))
	if err != nil {
		t.Fatalf("parse() error = %v", err)
	}
	if sub, _ := tok.Subject(); sub != testSubject {
		t.Errorf("sub = %q, want %q", sub, testSubject)
	}
	var role string
	if err := tok.Get("role", &role); err != nil || role != testutil.TokenRole {
		t.Errorf("role = %q (err %v), want %q", role, err, testutil.TokenRole)
	}
}

func TestIssuer_SupabaseURLMatchesJWKSAndIssuer(t *testing.T) {
	issuer := testutil.NewIssuer(t)
	base := issuer.SupabaseURL()
	if issuer.JWKSURL() != base+"/auth/v1/.well-known/jwks.json" {
		t.Errorf("JWKSURL() = %q, want under %q", issuer.JWKSURL(), base)
	}
	if issuer.Issuer() != base+"/auth/v1" {
		t.Errorf("Issuer() = %q, want %q", issuer.Issuer(), base+"/auth/v1")
	}
}

func TestIssuer_Bearer(t *testing.T) {
	issuer := testutil.NewIssuer(t)
	set := fetchKeySet(t, issuer)

	header := issuer.Bearer(t, testSubject)
	token, ok := strings.CutPrefix(header, "Bearer ")
	if !ok {
		t.Fatalf("Bearer() = %q, want prefix %q", header, "Bearer ")
	}
	if _, err := parse(set, issuer, token); err != nil {
		t.Errorf("parse() error = %v", err)
	}
}

func TestIssuer_ExpiredTokenIsRejected(t *testing.T) {
	issuer := testutil.NewIssuer(t)
	set := fetchKeySet(t, issuer)

	c := issuer.DefaultClaims(testSubject)
	c.IssuedAt = time.Now().Add(-2 * time.Hour)
	c.ExpiresAt = time.Now().Add(-time.Hour)
	if _, err := parse(set, issuer, issuer.Token(t, c)); err == nil {
		t.Error("parse() error = nil, want expired error")
	}
}

func TestIssuer_OtherIssuerTokenIsRejected(t *testing.T) {
	issuer := testutil.NewIssuer(t)
	other := testutil.NewIssuer(t)
	set := fetchKeySet(t, issuer)

	// 別の鍵で署名し、iss だけ合わせたトークン。
	c := other.DefaultClaims(testSubject)
	c.Issuer = issuer.Issuer()
	if _, err := parse(set, issuer, other.Token(t, c)); err == nil {
		t.Error("parse() error = nil, want signature error")
	}
}

func TestIssuer_EmptyClaimIsOmitted(t *testing.T) {
	issuer := testutil.NewIssuer(t)
	set := fetchKeySet(t, issuer)

	c := issuer.DefaultClaims("")
	tok, err := parse(set, issuer, issuer.Token(t, c))
	if err != nil {
		t.Fatalf("parse() error = %v", err)
	}
	if _, ok := tok.Subject(); ok {
		t.Error("sub is present, want omitted")
	}
}
