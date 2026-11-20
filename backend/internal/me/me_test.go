package me

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2/humatest"
	"github.com/google/uuid"

	"github.com/chrom9103/air-drop/backend/internal/auth"
	"github.com/chrom9103/air-drop/backend/internal/problem"
	"github.com/chrom9103/air-drop/backend/internal/profile"
	"github.com/chrom9103/air-drop/backend/internal/testutil"
)

// fakeProfiles は、Profiles の偽物。1人の利用者の行を持ち、書き換えの呼び出しを記録する。
// 認証のミドルウェア（auth.Authorize）にも、同じ行を返す。
type fakeProfiles struct {
	p        profile.Profile
	err      error // AgreeGuidelines・UpdateNickname が返すエラー
	agreed   int
	nickname *string
}

func (f *fakeProfiles) ensure(_ context.Context, id uuid.UUID) (profile.Profile, error) {
	f.p.ID = id
	return f.p, nil
}

func (f *fakeProfiles) AgreeGuidelines(_ context.Context, id uuid.UUID) (profile.Profile, error) {
	f.agreed++
	if f.err != nil {
		return profile.Profile{}, f.err
	}
	if id != f.p.ID {
		return profile.Profile{}, errors.New("fakeProfiles: other user")
	}
	if f.p.GuidelinesAgreedAt == nil {
		at := time.Now()
		f.p.GuidelinesAgreedAt = &at
	}
	return f.p, nil
}

func (f *fakeProfiles) UpdateNickname(_ context.Context, id uuid.UUID, nickname string) (profile.Profile, error) {
	f.nickname = &nickname
	if f.err != nil {
		return profile.Profile{}, f.err
	}
	if id != f.p.ID {
		return profile.Profile{}, errors.New("fakeProfiles: other user")
	}
	f.p.Nickname = &nickname
	return f.p, nil
}

// newTestAPI は、本番と同じ設定とミドルウェア（testutil.NewHandlerAPI）で /v1/me を登録した API を作る。
// 認可のミドルウェアにも、f の行を返す。
func newTestAPI(t *testing.T, f *fakeProfiles) humatest.TestAPI {
	t.Helper()
	api := testutil.NewHandlerAPI(t, auth.ProfileEnsurerFunc(f.ensure))
	New(f).Register(api)
	return api
}

// ideographicSpace は、全角スペース（U+3000）。JavaScript の trim も除く。
var ideographicSpace = string(rune(0x3000))

// newUser は、ガイドラインに未同意の利用者。agreedUser は、同意済みの利用者。
func newUser() *fakeProfiles    { return &fakeProfiles{p: testutil.NewProfile()} }
func agreedUser() *fakeProfiles { return &fakeProfiles{p: testutil.AgreedProfile()} }

// TestGetMe は、未同意でも自分の状態を返し、仕様のキーだけを持つことを確かめる（docs/api/v1/me.md）。
func TestGetMe(t *testing.T) {
	f := newUser()
	api := newTestAPI(t, f)

	rec := api.Get("/v1/me", testutil.Bearer())

	testutil.ExpectStatus(t, rec, http.StatusOK)
	body := testutil.DecodeJSON(t, rec)
	delete(body, "$schema")
	want := map[string]any{
		"role":              "user",
		"nickname":          nil,
		"guidelines_agreed": false,
		"suspended":         false,
		"o2":                map[string]any{"ready": true, "ready_at": nil},
	}
	got, _ := json.Marshal(body)
	wantJSON, _ := json.Marshal(want)
	if string(got) != string(wantJSON) {
		t.Errorf("body = %s, want %s", got, wantJSON)
	}
}

// TestAgreeGuidelines は、未同意でも同意でき、同意した状態を返すことを確かめる。
func TestAgreeGuidelines(t *testing.T) {
	f := newUser()
	api := newTestAPI(t, f)

	rec := api.Post("/v1/me/guidelines-agreement", testutil.Bearer())

	testutil.ExpectStatus(t, rec, http.StatusOK)
	if f.agreed != 1 {
		t.Errorf("AgreeGuidelines calls = %d, want 1", f.agreed)
	}
	if body := testutil.DecodeJSON(t, rec); body["guidelines_agreed"] != true {
		t.Errorf("guidelines_agreed = %v, want true", body["guidelines_agreed"])
	}
}

// writeRequest は、profiles を書き換えるリクエストと、その書き換えが起きる利用者の行。
// 同意は、すでに同意していれば書き換えないので、未同意の利用者で送る。
type writeRequest struct {
	name   string
	user   func() *fakeProfiles
	method string
	path   string
	body   string // 空ならボディを付けない
}

var writeRequests = []writeRequest{
	{"同意", newUser, http.MethodPost, "/v1/me/guidelines-agreement", ""},
	{"ニックネーム", agreedUser, http.MethodPatch, "/v1/me", `{"nickname":"あおぞら"}`},
}

// TestAgreeGuidelines_AlreadyAgreed は、すでに同意していれば、DB に書き込まずに同意した状態を返すことを確かめる。
func TestAgreeGuidelines_AlreadyAgreed(t *testing.T) {
	f := agreedUser()
	api := newTestAPI(t, f)

	rec := api.Post("/v1/me/guidelines-agreement", testutil.Bearer())

	testutil.ExpectStatus(t, rec, http.StatusOK)
	if f.agreed != 0 {
		t.Errorf("AgreeGuidelines calls = %d, want 0", f.agreed)
	}
	if body := testutil.DecodeJSON(t, rec); body["guidelines_agreed"] != true {
		t.Errorf("guidelines_agreed = %v, want true", body["guidelines_agreed"])
	}
}

// TestUpdateErrors は、profiles の書き換えのエラーを、利用者がいなければ 401、それ以外は 500 にすることを確かめる。
func TestUpdateErrors(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want problem.Code
	}{
		{"利用者が消えた", profile.ErrNotFound, problem.Unauthorized},
		{"DB のエラー", errors.New("connection refused"), problem.InternalError},
	}
	for _, tt := range tests {
		for _, r := range writeRequests {
			t.Run(tt.name+"/"+r.name, func(t *testing.T) {
				f := r.user()
				f.err = tt.err
				rec := testutil.Send(t, newTestAPI(t, f), testutil.Request{Method: r.method, Path: r.path, Body: r.body})

				testutil.ExpectProblem(t, rec, tt.want)
				if strings.Contains(rec.Body.String(), "connection refused") {
					t.Errorf("body leaks the database error: %s", rec.Body.String())
				}
			})
		}
	}
}

// TestUpdateMe は、前後の空白を除いたニックネームを保存し、保存した後の状態を返すことを確かめる。
func TestUpdateMe(t *testing.T) {
	nel := string(rune(0x0085))
	bom := string(rune(0xFEFF))
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{"そのまま", "あおぞら", "あおぞら"},
		{"前後の空白を除く", " \t" + ideographicSpace + "あおぞら\n ", "あおぞら"},
		{"BOM は除く（JavaScript の trim と同じ）", bom + "あおぞら" + bom, "あおぞら"},
		{"16字ちょうど", strings.Repeat("あ", NicknameMaxRunes), strings.Repeat("あ", NicknameMaxRunes)},
		{"空白を除いて16字", "  " + strings.Repeat("あ", NicknameMaxRunes) + "  ", strings.Repeat("あ", NicknameMaxRunes)},
		{"絵文字は1字", strings.Repeat("😀", NicknameMaxRunes), strings.Repeat("😀", NicknameMaxRunes)},
		{"NEL は除かない（JavaScript の trim と同じ）", nel + "あ", nel + "あ"},
		{"間の空白は残す", "あお ぞら", "あお ぞら"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := agreedUser()
			api := newTestAPI(t, f)

			rec := api.Patch("/v1/me", testutil.Bearer(), map[string]any{"nickname": tt.raw})

			testutil.ExpectStatus(t, rec, http.StatusOK)
			if f.nickname == nil || *f.nickname != tt.want {
				t.Errorf("saved nickname = %q, want %q", deref(f.nickname), tt.want)
			}
			if body := testutil.DecodeJSON(t, rec); body["nickname"] != tt.want {
				t.Errorf("body.nickname = %v, want %q", body["nickname"], tt.want)
			}
		})
	}
}

func deref(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}

// TestUpdateMe_Rejects は、範囲外や形の誤ったボディを 400 invalid_request にし、保存しないことを確かめる。
// 入力値はレスポンスに含めない。
func TestUpdateMe_Rejects(t *testing.T) {
	const secret = "ひみつの名前"
	tests := []struct {
		name string
		body string
	}{
		{"空", `{"nickname":""}`},
		{"空白だけ", `{"nickname":" ` + ideographicSpace + ` "}`},
		{"17字", `{"nickname":"` + strings.Repeat("あ", NicknameMaxRunes+1) + `"}`},
		{"U+0000 を含む", `{"nickname":"` + secret + `\u0000"}`},
		{"キーがない", `{}`},
		{"型が違う", `{"nickname":1}`},
		{"null", `{"nickname":null}`},
		{"知らないキーがある", `{"nickname":"` + secret + `","role":"admin"}`},
		{"大文字小文字の違うキー", `{"Nickname":"` + secret + `"}`},
		{"壊れた JSON", `{"nickname":"` + secret},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := agreedUser()
			api := newTestAPI(t, f)

			rec := api.Patch("/v1/me", testutil.Bearer(), "Content-Type: application/json", strings.NewReader(tt.body))

			testutil.ExpectProblem(t, rec, problem.InvalidRequest)
			if f.nickname != nil {
				t.Error("UpdateNickname was called for an invalid body")
			}
			if strings.Contains(rec.Body.String(), secret) {
				t.Errorf("body leaks the input: %s", rec.Body.String())
			}
		})
	}
}

// TestState_Tank は、O2 のタンクの状態を、最後に O2 を送った時刻から 1 時間で満タンになるとして計算することを確かめる。
func TestState_Tank(t *testing.T) {
	now := time.Date(2026, 10, 27, 3, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) *time.Time { v := now.Add(-d); return &v }
	at := func(d time.Duration) *time.Time { v := now.Add(d); return &v }

	tests := []struct {
		name        string
		lastUsed    *time.Time
		wantReady   bool
		wantReadyAt *time.Time
	}{
		{"送ったことがない（作成直後）", nil, true, nil},
		{"送った直後", ago(0), false, at(time.Hour)},
		{"20分前に送った", ago(20 * time.Minute), false, at(40 * time.Minute)},
		{"ちょうど1時間前に送った", ago(time.Hour), true, nil},
		{"2時間前に送った", ago(2 * time.Hour), true, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := state(profile.Profile{Role: "user", O2LastUsedAt: tt.lastUsed}, now)
			if got.O2.Ready != tt.wantReady {
				t.Errorf("ready = %v, want %v", got.O2.Ready, tt.wantReady)
			}
			switch {
			case tt.wantReadyAt == nil && got.O2.ReadyAt != nil:
				t.Errorf("ready_at = %v, want nil", *got.O2.ReadyAt)
			case tt.wantReadyAt != nil && (got.O2.ReadyAt == nil || !got.O2.ReadyAt.Equal(*tt.wantReadyAt)):
				t.Errorf("ready_at = %v, want %v", got.O2.ReadyAt, *tt.wantReadyAt)
			}
		})
	}
}

// TestState_Profile は、権限・ニックネーム・同意・投稿停止を profiles の行から写すことを確かめる。
func TestState_Profile(t *testing.T) {
	now := time.Now()
	nickname := "あおぞら"

	got := state(profile.Profile{
		Role:               "admin",
		Nickname:           &nickname,
		GuidelinesAgreedAt: &now,
		SuspendedAt:        &now,
	}, now)

	if got.Role != "admin" || got.Nickname == nil || *got.Nickname != nickname || !got.GuidelinesAgreed || !got.Suspended {
		t.Errorf("state = role %q, nickname set %v, agreed %v, suspended %v; want admin, set, true, true",
			got.Role, got.Nickname != nil, got.GuidelinesAgreed, got.Suspended)
	}
}
