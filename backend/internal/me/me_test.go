// me_test.go は、/v1/me のエンドポイントを HTTP の入出力で確かめる。
// testutil を使うので、import の循環を避けるため外側のパッケージ（me_test）にする。
package me_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chrom9103/air-drop/backend/internal/auth"
	"github.com/chrom9103/air-drop/backend/internal/database/sqlcgen"
	"github.com/chrom9103/air-drop/backend/internal/me"
	"github.com/chrom9103/air-drop/backend/internal/problem"
	"github.com/chrom9103/air-drop/backend/internal/profile"
	"github.com/chrom9103/air-drop/backend/internal/testutil"
)

// leakyMessage は、DB のエラーの文言。値（ここではニックネーム）を含みうるので、レスポンスにもログにも出してはいけない。
const leakyMessage = `new row for relation "profiles" violates check constraint: nickname=ひみつ`

// failingDB は、どの呼び出しも leakyMessage のエラーで失敗する DB。
// 期限のない context で呼ばれた回数（noDeadline）も数える。
type failingDB struct{ calls, noDeadline int }

func (d *failingDB) record(ctx context.Context) {
	d.calls++
	if _, ok := ctx.Deadline(); !ok {
		d.noDeadline++
	}
}

func (d *failingDB) Exec(ctx context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
	d.record(ctx)
	return pgconn.CommandTag{}, errors.New(leakyMessage)
}

func (d *failingDB) Query(ctx context.Context, _ string, _ ...any) (pgx.Rows, error) {
	d.record(ctx)
	return nil, errors.New(leakyMessage)
}

func (d *failingDB) QueryRow(ctx context.Context, _ string, _ ...any) pgx.Row {
	d.record(ctx)
	return errRow{}
}

type errRow struct{}

func (errRow) Scan(...any) error { return errors.New(leakyMessage) }

// newAPI は、認証のミドルウェアと /v1/me を持つ API を作る。トークンの値をそのまま利用者 ID として扱い、
// profiles の行は row を返す（ID はトークンの値にする）。
func newAPI(t *testing.T, db sqlcgen.DBTX, row profile.Profile) humatest.TestAPI {
	t.Helper()
	api := testutil.NewAPI(t)
	verifier := auth.VerifierFunc(func(_ context.Context, token string) (uuid.UUID, error) {
		return uuid.Parse(token)
	})
	profiles := auth.ProfileEnsurerFunc(func(_ context.Context, id uuid.UUID) (profile.Profile, error) {
		p := row
		p.ID = id
		return p, nil
	})
	api.UseMiddleware(auth.Authenticate(api, verifier))
	api.UseMiddleware(auth.Authorize(api, profiles))
	me.New(profile.NewStore(db)).Register(api)
	return api
}

func bearer(id uuid.UUID) string { return "Authorization: Bearer " + id.String() }

func agreedProfile() profile.Profile {
	now := time.Now()
	return profile.Profile{Role: profile.RoleUser, GuidelinesAgreedAt: &now}
}

func decode(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatalf("body is not a JSON object: %v", err)
	}
	return m
}

// TestGetMe_ReturnsProfileState は、GET /v1/me が認証のミドルウェアが読んだ行から状態を返し、
// 未設定の nickname と満タンの ready_at を null として返すことを確かめる。DB は呼ばない。
func TestGetMe_ReturnsProfileState(t *testing.T) {
	db := &failingDB{}
	api := newAPI(t, db, profile.Profile{Role: profile.RoleUser})

	resp := api.Get("/v1/me", bearer(uuid.New()))

	if resp.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.Code, http.StatusOK)
	}
	body := decode(t, resp.Body.Bytes())
	for _, key := range []string{"role", "nickname", "guidelines_agreed", "suspended", "o2"} {
		if _, ok := body[key]; !ok {
			t.Errorf("body has no %q", key)
		}
	}
	if body["nickname"] != nil || body["guidelines_agreed"] != false {
		t.Errorf("body = %v, want nickname null and guidelines_agreed false", body)
	}
	o2, _ := body["o2"].(map[string]any)
	if v, ok := o2["ready_at"]; !ok || v != nil || o2["ready"] != true {
		t.Errorf("o2 = %v, want {ready: true, ready_at: null}", o2)
	}
	if db.calls != 0 {
		t.Errorf("DB calls = %d, want 0", db.calls)
	}
}

// TestUpdateMe_InvalidBody は、PATCH /v1/me の不正な入力を、DB を呼ばずに 400 invalid_request で断り、
// 入力値をレスポンスに出さないことを確かめる。
func TestUpdateMe_InvalidBody(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{"nickname がない", `{}`},
		{"空", `{"nickname": ""}`},
		{"空白だけ", `{"nickname": "   "}`},
		{"上限を超える", `{"nickname": "` + strings.Repeat("ひ", me.NicknameMaxRunes+1) + `"}`},
		{"U+0000 を含む", `{"nickname": "ひ\u0000み"}`},
		{"文字列ではない", `{"nickname": 123}`},
		{"JSON ではない", `ひみつ`},
		{"null", `{"nickname": null}`},
		{"キーの大文字小文字が違う", `{"Nickname": "ひみつ"}`},
		{"キーが重なる", `{"nickname": "ひみつ", "nickname": "ひなた"}`},
		{"知らないキー", `{"nick": "ひみつ"}`},
		{"知らないキーが足される", `{"nickname": "ひみつ", "role": "admin"}`},
		{"オブジェクトではない", `["ひみつ"]`},
		{"後ろに値が続く", `{"nickname": "ひみつ"} {}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := &failingDB{}
			api := newAPI(t, db, agreedProfile())

			resp := api.Patch("/v1/me", bearer(uuid.New()), "Content-Type: application/json", strings.NewReader(tt.body))

			if resp.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d", resp.Code, http.StatusBadRequest)
			}
			body := decode(t, resp.Body.Bytes())
			if body["code"] != string(problem.InvalidRequest) {
				t.Errorf("code = %v, want %q", body["code"], problem.InvalidRequest)
			}
			if _, ok := body["errors"]; ok {
				t.Error("body has errors")
			}
			if strings.Contains(resp.Body.String(), "ひ") {
				t.Error("body leaks the input")
			}
			if db.calls != 0 {
				t.Errorf("DB calls = %d, want 0", db.calls)
			}
		})
	}
}

// TestUpdateMe_GuidelinesRequired は、未同意の利用者の PATCH /v1/me を、入力を読む前に 403 guidelines_required で断ることを確かめる。
func TestUpdateMe_GuidelinesRequired(t *testing.T) {
	db := &failingDB{}
	api := newAPI(t, db, profile.Profile{Role: profile.RoleUser})

	for _, body := range []string{`{"nickname": "あおぞら"}`, `{}`} {
		resp := api.Patch("/v1/me", bearer(uuid.New()), "Content-Type: application/json", strings.NewReader(body))
		if resp.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want %d", resp.Code, http.StatusForbidden)
		}
		if got := decode(t, resp.Body.Bytes())["code"]; got != string(problem.GuidelinesRequired) {
			t.Errorf("code = %v, want %q", got, problem.GuidelinesRequired)
		}
	}
	if db.calls != 0 {
		t.Errorf("DB calls = %d, want 0", db.calls)
	}
}

// TestHandlers_HideDBError は、DB のエラーで失敗したとき、500 internal_error を返し、
// エラーの文言をレスポンスにもログにも出さず、ログに原因（エラーの型）を出すことを確かめる（#91）。
func TestHandlers_HideDBError(t *testing.T) {
	for _, w := range dbWrites {
		t.Run(w.name, func(t *testing.T) {
			var logs bytes.Buffer
			problem.SetLogger(slog.New(slog.NewJSONHandler(&logs, nil)))
			t.Cleanup(func() { problem.SetLogger(slog.New(slog.DiscardHandler)) })
			db := &failingDB{}
			api := newAPI(t, db, agreedProfile())

			resp := w.do(api)

			if resp.Code != http.StatusInternalServerError {
				t.Fatalf("status = %d, want %d", resp.Code, http.StatusInternalServerError)
			}
			if got := decode(t, resp.Body.Bytes())["code"]; got != string(problem.InternalError) {
				t.Errorf("code = %v, want %q", got, problem.InternalError)
			}
			for _, leak := range []string{"ひみつ", "violates", "あおぞら"} {
				if strings.Contains(resp.Body.String(), leak) {
					t.Errorf("body leaks %q", leak)
				}
				if strings.Contains(logs.String(), leak) {
					t.Errorf("log leaks %q", leak)
				}
			}
			if !strings.Contains(logs.String(), "*errors.errorString") {
				t.Errorf("log does not have the error type: %q", logs.String())
			}
			if db.calls == 0 {
				t.Error("DB was not called")
			}
		})
	}
}

// dbWrites は、DB を書き換えるエンドポイントの呼び出し。DB の呼び出し方を確かめるテストで使う。
var dbWrites = []struct {
	name string
	do   func(api humatest.TestAPI) *httptest.ResponseRecorder
}{
	{"ガイドラインに同意する", func(api humatest.TestAPI) *httptest.ResponseRecorder {
		return api.Post("/v1/me/guidelines-agreement", bearer(uuid.New()))
	}},
	{"ニックネームを設定する", func(api humatest.TestAPI) *httptest.ResponseRecorder {
		return api.Patch("/v1/me", bearer(uuid.New()), "Content-Type: application/json",
			strings.NewReader(`{"nickname": "あおぞら"}`))
	}},
}

// TestHandlers_DBCallsHaveDeadline は、DB を書き換えるエンドポイントが、期限を付けて DB を呼ぶことを確かめる。
// DB や pooler が応答しないときに、リクエストと接続が止まったままにならないように。
func TestHandlers_DBCallsHaveDeadline(t *testing.T) {
	for _, w := range dbWrites {
		t.Run(w.name, func(t *testing.T) {
			db := &failingDB{}
			api := newAPI(t, db, agreedProfile())

			w.do(api)

			if db.calls == 0 {
				t.Fatal("DB was not called")
			}
			if db.noDeadline != 0 {
				t.Errorf("DB calls without a deadline = %d, want 0", db.noDeadline)
			}
		})
	}
}

// goneDB は、どの問い合わせも行を返さない DB。認証の後に利用者が消えた場合を作る。
type goneDB struct{ failingDB }

func (d *goneDB) QueryRow(ctx context.Context, _ string, _ ...any) pgx.Row {
	d.record(ctx)
	return noRow{}
}

type noRow struct{}

func (noRow) Scan(...any) error { return pgx.ErrNoRows }

// TestHandlers_UserGone は、DB を書き換えるエンドポイントで、認証の後に利用者が消えていたら
// 500 ではなく 401 unauthorized を返すことを確かめる。
func TestHandlers_UserGone(t *testing.T) {
	for _, w := range dbWrites {
		t.Run(w.name, func(t *testing.T) {
			api := newAPI(t, &goneDB{}, agreedProfile())

			resp := w.do(api)

			if resp.Code != http.StatusUnauthorized {
				t.Fatalf("status = %d, want %d", resp.Code, http.StatusUnauthorized)
			}
			if got := decode(t, resp.Body.Bytes())["code"]; got != string(problem.Unauthorized) {
				t.Errorf("code = %v, want %q", got, problem.Unauthorized)
			}
		})
	}
}

// TestAgreeGuidelines_KeepsFirstTime は、同意を2回送っても、最初に同意した時刻のままにすることを確かめる（統合テスト）。
func TestAgreeGuidelines_KeepsFirstTime(t *testing.T) {
	tx := testutil.NewTx(t)
	id := testutil.CreateUser(t, tx)
	ctx := context.Background()
	first := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	if _, err := tx.Exec(ctx, `update public.profiles set guidelines_agreed_at = $2 where id = $1`, id, first); err != nil {
		t.Fatal(err)
	}
	api := newAPI(t, tx, agreedProfile())

	resp := api.Post("/v1/me/guidelines-agreement", bearer(uuid.UUID(id.Bytes)))

	if resp.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.Code, http.StatusOK)
	}
	if got := decode(t, resp.Body.Bytes())["guidelines_agreed"]; got != true {
		t.Errorf("guidelines_agreed = %v, want true", got)
	}
	var agreedAt pgtype.Timestamptz
	if err := tx.QueryRow(ctx, `select guidelines_agreed_at from public.profiles where id = $1`, id).Scan(&agreedAt); err != nil {
		t.Fatal(err)
	}
	if !agreedAt.Time.Equal(first) {
		t.Errorf("guidelines_agreed_at = %v, want %v", agreedAt.Time, first)
	}
}

// TestRegister_OpenAPI は、3つのエンドポイントが Bearer の認証付きで OpenAPI に載り、
// PATCH /v1/me のリクエストボディが JSON（MeUpdate）だけになることを確かめる。フロントの生成コードがこれを使う。
// 返しうるエラーのステータスが responses に載り、返さないもの（403 は PATCH だけ、422 はどれも返さない）が載らないことも確かめる。
func TestRegister_OpenAPI(t *testing.T) {
	api := testutil.NewAPI(t)
	me.New(profile.NewStore(nil)).Register(api)
	paths := api.OpenAPI().Paths

	ops := map[string]*huma.Operation{
		"GET /v1/me":                       paths["/v1/me"].Get,
		"POST /v1/me/guidelines-agreement": paths["/v1/me/guidelines-agreement"].Post,
		"PATCH /v1/me":                     paths["/v1/me"].Patch,
	}
	wantResponses := map[string][]string{
		"GET /v1/me":                       {"200", "401", "429", "500"},
		"POST /v1/me/guidelines-agreement": {"200", "401", "429", "500"},
		"PATCH /v1/me":                     {"200", "400", "401", "403", "429", "500"},
	}
	for name, op := range ops {
		if op == nil {
			t.Errorf("OpenAPI has no %s", name)
			continue
		}
		if len(op.Security) != 1 || op.Security[0][auth.SchemeName] == nil {
			t.Errorf("%s does not declare the bearer security", name)
		}
		if got := slices.Sorted(maps.Keys(op.Responses)); !slices.Equal(got, wantResponses[name]) {
			t.Errorf("%s responses = %v, want %v", name, got, wantResponses[name])
		}
	}
	if patch := ops["PATCH /v1/me"]; patch != nil {
		content := patch.RequestBody.Content
		if len(content) != 1 || content["application/json"] == nil || content["application/json"].Schema.Ref != "#/components/schemas/MeUpdate" {
			t.Errorf("PATCH /v1/me request body = %v, want only application/json with MeUpdate", content)
		}
	}
}
