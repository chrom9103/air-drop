//go:build acceptance

package acceptance

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/chrom9103/air-drop/backend/internal/auth"
	"github.com/chrom9103/air-drop/backend/internal/authadmin"
	"github.com/chrom9103/air-drop/backend/internal/database"
	"github.com/chrom9103/air-drop/backend/internal/location"
	"github.com/chrom9103/air-drop/backend/internal/logging"
	"github.com/chrom9103/air-drop/backend/internal/profile"
	"github.com/chrom9103/air-drop/backend/internal/server"
	"github.com/chrom9103/air-drop/backend/internal/storage"
	"github.com/chrom9103/air-drop/backend/internal/testutil"
)

// テストで使う秘密の値。本物の値ではない。
const (
	testServiceRoleKey    = "sb_secret_acceptance-test-key"
	testInternalAPISecret = "acceptance-test-internal-secret"
)

// appDeps は、サーバー全体のハンドラーを組み立てるのに使う依存。
// 本番では cmd/api が環境変数から作るものを、テスト用の値で渡す。
type appDeps struct {
	// Ctx は、サーバーが動いている間続く context（cmd/api の baseCtx の代わり）。テストが終わると止まる。
	Ctx context.Context
	// Logger は、ログを h.logs に書き出す。ログに個人情報が出ていないかを、テストの最後に確かめる。
	Logger *slog.Logger
	// DB は、テストのトランザクション。最後にロールバックする。
	DB database.DB
	// SupabaseURL は、偽の Supabase の URL（SUPABASE_URL の代わり）。
	// JWKS は <SupabaseURL>/auth/v1/.well-known/jwks.json にあり、Storage と Auth の管理 API もここで受ける。
	SupabaseURL string
	// ServiceRoleKey は、SUPABASE_SERVICE_ROLE_KEY の代わり。
	ServiceRoleKey string
	// InternalAPISecret は、INTERNAL_API_SECRET の代わり。
	InternalAPISecret string
}

// buildHandler は、テストで呼ぶサーバー全体のハンドラーを作る。
//
// 受け入れテストのうち、実装に合わせて書き換えるのはこの関数だけにする。
// 各 API の PR で、サーバーが依存（DB、Storage、内部 API の秘密鍵など）を受け取るようになったら、
// d の値を渡すように書き換える。認証は cmd/api と同じく、SupabaseURL の JWKS で確かめる。
func buildHandler(d appDeps) (http.Handler, error) {
	verifier, err := auth.NewJWKSVerifier(d.Ctx, d.SupabaseURL)
	if err != nil {
		return nil, err
	}
	// ぼかす幅は、仕様書の仮の値（provisional_test.go）にする。
	blurrer, err := location.NewBlurrer(provisionalBlurMaxM)
	if err != nil {
		return nil, err
	}
	deps := server.Deps{
		// DB と profiles の行は、本番と同じく DB を使う（テストのトランザクションの中なので、最後にロールバックされる）。
		DB:       d.DB,
		Profiles: profile.NewStore(d.DB),
		// Storage は偽の Supabase に向ける。署名付き URL の有効期限は、仕様書の案の値（provisional_test.go）にする。
		Storage: storage.New(storage.Config{
			SupabaseURL:    d.SupabaseURL,
			ServiceRoleKey: d.ServiceRoleKey,
			SignedURLTTL:   provisionalSignedURLTTL,
		}),
		// 位置の確認のしきい値は、仕様書の案の値（provisional_test.go）にする。
		Location: location.NewChecker(location.Config{
			MaxAccuracyM: provisionalAccuracyLimitM,
			MaxSpeedMPS:  provisionalMaxSpeedMPS,
		}),
		Blurrer: blurrer,
		// Auth の管理 API（利用者の削除）も偽の Supabase に向ける。偽物はテストのトランザクションで auth.users の行を消す。
		AuthAdmin: authadmin.New(authadmin.Config{
			SupabaseURL:    d.SupabaseURL,
			ServiceRoleKey: d.ServiceRoleKey,
		}),
	}
	// 本番の起動時（cmd/api）と同じく、依存の渡し忘れをリクエストの前に見つける。
	if err := deps.Validate(); err != nil {
		return nil, err
	}
	// レート制限は internal/ratelimit のテストで確かめる。ここでは各 API の受け入れ条件を見るので、
	// 同じ利用者で何度呼んでも上限に届かない値にする。CORS はブラウザを使わないので許可しない。
	// 内部 API の秘密鍵は、cmd/api の INTERNAL_API_SECRET の代わりに d.InternalAPISecret を渡す。
	return server.New(d.Logger, verifier, deps, server.Options{
		RateLimitPerMinute: 1_000_000,
		InternalAPISecret:  d.InternalAPISecret,
	}), nil
}

// harness は、1つのテストで使う環境（トランザクション、JWT の発行、偽の Supabase、ハンドラー）。
type harness struct {
	t       *testing.T
	tx      pgx.Tx
	issuer  *testutil.Issuer
	fake    *fakeSupabase
	handler http.Handler
	logs    *bytes.Buffer
	// sensitive は、ログに出てはいけない値（トークン、ニックネーム、本文、署名付き URL など）。
	sensitive []string
}

// newHarness は、テストの環境を作る。DATABASE_URL がなければ失敗させる
// （受け入れテストを流すと決めて実行しているので、黙って飛ばさない）。
func newHarness(t *testing.T) *harness {
	t.Helper()
	if os.Getenv("DATABASE_URL") == "" {
		t.Fatal("acceptance: DATABASE_URL が必要です（開発用 Supabase の接続文字列を環境変数に入れてください）")
	}

	h := &harness{
		t:      t,
		tx:     testutil.NewTx(t),
		issuer: testutil.NewIssuer(t),
		logs:   &bytes.Buffer{},
	}
	h.fake = newFakeSupabase(t, h)
	h.ensureCampus()
	h.addSensitive(testServiceRoleKey, testInternalAPISecret, fakeUploadToken, fakeReadToken,
		defaultDisplayName, defaultBodyText)

	handler, err := buildHandler(appDeps{
		Ctx:               t.Context(),
		Logger:            logging.New(h.logs, slog.LevelDebug),
		DB:                h.tx,
		SupabaseURL:       h.fake.URL(),
		ServiceRoleKey:    testServiceRoleKey,
		InternalAPISecret: testInternalAPISecret,
	})
	if err != nil {
		t.Fatalf("サーバーのハンドラーを組み立てられません: %v", err)
	}
	h.handler = handler

	t.Cleanup(h.checkLogs)
	return h
}

// addSensitive は、ログに出てはいけない値を足す。
func (h *harness) addSensitive(values ...string) {
	for _, v := range values {
		if v != "" {
			h.sensitive = append(h.sensitive, v)
		}
	}
}

// claims は、sub の利用者がログインしたときと同じ形のクレームを返す。
// iss は、サーバーに SUPABASE_URL として渡した偽の Supabase の URL に合わせる
// （本物の Supabase Auth も <SUPABASE_URL>/auth/v1 を iss にする）。
func (h *harness) claims(sub string) testutil.Claims {
	c := h.issuer.DefaultClaims(sub)
	c.Issuer = h.fake.URL() + "/auth/v1"
	return c
}

// bearer は、claims に署名したトークンを Authorization ヘッダーの値（"Bearer <JWT>"）にして返す。
func (h *harness) bearer(sub string) string {
	h.t.Helper()
	return "Bearer " + h.issuer.Token(h.t, h.claims(sub))
}

// checkLogs は、ログに個人情報や秘密の値が出ていないことを確かめる（docs/logging-and-errors.md）。
// 失敗のメッセージにも値そのものは出さない。
func (h *harness) checkLogs() {
	logs := h.logs.String()
	for i, v := range h.sensitive {
		if strings.Contains(logs, v) {
			h.t.Errorf("ログに、個人情報か秘密の値が出ています（%d 番目に登録した値。値は伏せます）", i)
		}
	}
}

// response は、ハンドラーが返したレスポンス。
type response struct {
	Status int
	Header http.Header
	Body   []byte
}

// do は、ハンドラーに HTTP のリクエストを送る。authorization が空なら Authorization ヘッダーを付けない。
// body が nil でなければ JSON にして送る。
func (h *harness) do(method, path, authorization string, body any) response {
	h.t.Helper()
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			h.t.Fatalf("リクエストの本文を JSON にできません: %v", err)
		}
		reader = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	rec := httptest.NewRecorder()
	h.handler.ServeHTTP(rec, req)
	return response{Status: rec.Code, Header: rec.Header(), Body: rec.Body.Bytes()}
}

// as は、利用者 u としてリクエストを送る。
func (h *harness) as(u user, method, path string, body any) response {
	h.t.Helper()
	return h.do(method, path, u.Bearer, body)
}

// decode は、レスポンスの本文を v に読み込む。
func (r response) decode(t *testing.T, v any) {
	t.Helper()
	if err := json.Unmarshal(r.Body, v); err != nil {
		t.Fatalf("レスポンスの本文が JSON ではありません（status = %d）: %v", r.Status, err)
	}
}

// object は、レスポンスの本文を JSON のオブジェクトとして読み込む。
func (r response) object(t *testing.T) map[string]any {
	t.Helper()
	var m map[string]any
	r.decode(t, &m)
	return m
}
