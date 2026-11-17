//go:build acceptance

package acceptance

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/chrom9103/air-drop/backend/internal/database"
	"github.com/chrom9103/air-drop/backend/internal/logging"
	"github.com/chrom9103/air-drop/backend/internal/server"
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
// 各 API の PR で、サーバーが依存（DB、認証、Storage、内部 API の秘密鍵など）を受け取るようになったら、
// d の値を渡すように書き換える。今は依存を受け取る口がないので、/health だけのハンドラーを返す。
func buildHandler(d appDeps) http.Handler {
	return server.New(d.Logger)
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

	h.handler = buildHandler(appDeps{
		Logger:            logging.New(h.logs, slog.LevelDebug),
		DB:                h.tx,
		SupabaseURL:       h.fake.URL(),
		ServiceRoleKey:    testServiceRoleKey,
		InternalAPISecret: testInternalAPISecret,
	})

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
