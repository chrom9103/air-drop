package testutil

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2/humatest"
	"github.com/google/uuid"

	"github.com/chrom9103/air-drop/backend/internal/apiconfig"
	"github.com/chrom9103/air-drop/backend/internal/auth"
	"github.com/chrom9103/air-drop/backend/internal/problem"
	"github.com/chrom9103/air-drop/backend/internal/profile"
)

// ハンドラーの単体テストの道具（docs/backend.md の「ハンドラーのテスト」）。
//
// 認証が要る、同意が要る、OpenAPI に返しうるエラーが載っている、といった全エンドポイントに共通の確認は、
// internal/server のテスト（endpoints_test.go）が、登録したすべての操作に対してまとめて行う。
// ハンドラーのテストでは、そのエンドポイントの業務のルールだけを書く。

// handlerTestRateLimit は、ハンドラーのテストのレート制限の上限。レート制限は internal/ratelimit のテストで確かめるので、
// 同じ利用者で何度呼んでも届かない値にする。
const handlerTestRateLimit = 1_000_000

// InternalAPISecret は、ハンドラーのテストの内部 API（/internal/...）の共有の秘密鍵。本物の値ではない。
// NewHandlerAPI が使い、内部 API のテストでは InternalBearer で送る。
const InternalAPISecret = "handler-test-internal-secret"

// NewHandlerAPI は、本番（server.New）と同じ Huma の設定とミドルウェア（apiconfig.UseMiddleware）を付けた
// humatest の API を作る。エンドポイントは呼び出し側で登録する。
//
// トークンは検証せず、その値（UUID の文字列）をそのまま利用者 ID として扱う（Bearer・Send を使う）。
// profiles は、認可のミドルウェアが返す、その利用者の profiles の行。決まった行でよければ FixedProfile を使う。
func NewHandlerAPI(t testing.TB, profiles auth.ProfileEnsurer) humatest.TestAPI {
	t.Helper()
	_, api := humatest.New(t, apiconfig.Config())
	verifier := auth.VerifierFunc(func(_ context.Context, token string) (uuid.UUID, error) {
		id, err := uuid.Parse(token)
		if err != nil {
			return uuid.Nil, auth.ErrInvalidToken
		}
		return id, nil
	})
	apiconfig.UseMiddleware(api, verifier, profiles, handlerTestRateLimit, InternalAPISecret)
	return api
}

// FixedProfile は、どの利用者にも p を返す auth.ProfileEnsurer。ID だけはリクエストの利用者 ID にする。
func FixedProfile(p profile.Profile) auth.ProfileEnsurer {
	return auth.ProfileEnsurerFunc(func(_ context.Context, id uuid.UUID) (profile.Profile, error) {
		p.ID = id
		return p, nil
	})
}

// NewProfile は、作られた直後の profiles の行（一般の利用者、ガイドライン未同意、ニックネーム未設定）。
func NewProfile() profile.Profile {
	return profile.Profile{Role: "user"}
}

// AgreedProfile は、ガイドラインに同意した一般の利用者の行（ニックネーム未設定）。
func AgreedProfile() profile.Profile {
	p := NewProfile()
	at := time.Now()
	p.GuidelinesAgreedAt = &at
	return p
}

// Bearer は、humatest の Get・Post などに渡す Authorization ヘッダー。利用者 ID は毎回新しく作る。
func Bearer() string {
	return BearerFor(uuid.New())
}

// InternalBearer は、内部 API を呼ぶときの Authorization ヘッダー（共有の秘密鍵 InternalAPISecret）。
func InternalBearer() string {
	return "Authorization: Bearer " + InternalAPISecret
}

// BearerFor は、利用者 userID の Authorization ヘッダー。
func BearerFor(userID uuid.UUID) string {
	return "Authorization: Bearer " + userID.String()
}

// Request は、Send で送るリクエスト。
type Request struct {
	Method string
	Path   string
	// Body は、JSON の文字列。空ならボディを付けない。値から作るときは JSON を使う。
	Body string
	// UserID は、リクエストの利用者。空なら毎回新しい利用者にする。
	UserID uuid.UUID
	// NoAuth が true なら、Authorization ヘッダーを付けない。
	NoAuth bool
	// Ctx は、リクエストの context。空なら context.Background()。
	Ctx context.Context
}

// Send は、r を api に送り、レスポンスを返す。humatest の Get・Post などで足りないとき（context を渡す、
// 決まった利用者で送る、Authorization を付けない、壊れた JSON を送るなど）に使う。
func Send(t testing.TB, api humatest.TestAPI, r Request) *httptest.ResponseRecorder {
	t.Helper()
	return SendTo(t, api.Adapter(), r)
}

// SendTo は、r を h（server.New が返すハンドラーなど）に送り、レスポンスを返す。
func SendTo(t testing.TB, h http.Handler, r Request) *httptest.ResponseRecorder {
	t.Helper()
	ctx := r.Ctx
	if ctx == nil {
		ctx = context.Background()
	}
	req := httptest.NewRequestWithContext(ctx, r.Method, r.Path, strings.NewReader(r.Body))
	if !r.NoAuth {
		userID := r.UserID
		if userID == uuid.Nil {
			userID = uuid.New()
		}
		req.Header.Set("Authorization", "Bearer "+userID.String())
	}
	if r.Body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// JSON は、v を JSON の文字列にする（Request.Body に入れる）。
func JSON(t testing.TB, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("testutil: marshal JSON: %v", err)
	}
	return string(b)
}

// DecodeJSON は、レスポンスの本文を map として読む。JSON でなければテストを止める。
func DecodeJSON(t testing.TB, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("testutil: body is not JSON: %q", rec.Body.String())
	}
	return body
}

// ExpectStatus は、レスポンスのステータスが want でなければ、本文を添えてテストを止める。
func ExpectStatus(t testing.TB, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status = %d, want %d: %s", rec.Code, want, rec.Body.String())
	}
}

// ExpectProblem は、レスポンスが code のエラー（ステータスは code.Status()、本文の code も同じ）であることを確かめる。
func ExpectProblem(t testing.TB, rec *httptest.ResponseRecorder, code problem.Code) {
	t.Helper()
	ExpectStatus(t, rec, code.Status())
	if got := DecodeJSON(t, rec)["code"]; got != string(code) {
		t.Errorf("code = %v, want %q", got, code)
	}
}

// CaptureProblemLogs は、problem のロガー（5xx の原因のログ）の出力を、テストの間だけ取り出す。
// エラーの原因がログに出ること、個人情報や署名付き URL がログに出ないことを確かめるのに使う。
// problem のロガーはパッケージで1つなので、使うテストは t.Parallel にしない。
func CaptureProblemLogs(t testing.TB) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	problem.SetLogger(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { problem.SetLogger(slog.New(slog.DiscardHandler)) })
	return &buf
}
