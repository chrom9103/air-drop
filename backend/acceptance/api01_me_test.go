//go:build acceptance

package acceptance

// API-01: 自分の状態・同意・ニックネーム（docs/api/v1/me.md）
//   GET   /v1/me
//   POST  /v1/me/guidelines-agreement
//   PATCH /v1/me
//
// ニックネームが未設定のときの 403 nickname_required は、Drop を置くエンドポイントで起きるので、
// API-03 のテスト（TestAPI03_NicknameRequired）で確かめる。

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/chrom9103/air-drop/backend/internal/problem"
)

var (
	api01GetMe  = endpoint{Method: http.MethodGet, Path: "/v1/me"}
	api01Agree  = endpoint{Method: http.MethodPost, Path: "/v1/me/guidelines-agreement"}
	api01Patch  = endpoint{Method: http.MethodPatch, Path: "/v1/me", Body: map[string]any{"nickname": "受け入れテスト"}}
	api01All    = []endpoint{api01GetMe, api01Agree, api01Patch}
	meStateKeys = []string{"role", "nickname", "guidelines_agreed", "suspended", "o2"}
)

// nicknameMaxRunes は、ニックネームとハンドルネームの文字数の上限（前後の空白を除く）。
// docs/api/v1/me.md（ハンドルネームは docs/api/v1/drops.md でニックネームと同じ制限）。
const nicknameMaxRunes = 16

func TestAPI01_OpenAPI(t *testing.T) {
	checkInOpenAPI(t, api01All...)
}

func TestAPI01_Auth(t *testing.T) {
	h := newHarness(t)
	checkAuthRequired(t, h, api01All...)
	// GET /v1/me と同意は、未同意でも使える。PATCH は Agreed。
	checkGuidelinesRequired(t, h, api01Patch)
}

// 初めてログインした利用者（profiles の行がない）でも GET /v1/me が使え、行が作られる。
func TestAPI01_GetMe_CreatesProfile(t *testing.T) {
	h := newHarness(t)
	u := h.newUser(withoutProfile())

	r := h.as(u, api01GetMe.Method, api01GetMe.Path, nil)
	expectStatus(t, r, http.StatusOK)
	body := r.object(t)
	assertKeysPresent(t, body, meStateKeys...)
	if body["role"] != "user" {
		t.Errorf("role = %v, want user", body["role"])
	}
	if body["nickname"] != nil {
		t.Errorf("nickname = %v, want null", body["nickname"])
	}
	if body["guidelines_agreed"] != false {
		t.Errorf("guidelines_agreed = %v, want false", body["guidelines_agreed"])
	}
	if body["suspended"] != false {
		t.Errorf("suspended = %v, want false", body["suspended"])
	}
	o2, _ := body["o2"].(map[string]any)
	if o2["ready"] != true || o2["ready_at"] != nil {
		t.Errorf("o2 = %v, want {ready: true, ready_at: null}（作成直後は満タン）", o2)
	}
	assertNoLeak(t, r)

	if n := h.count(`select count(*) from public.profiles where id = $1::uuid`, u.ID); n != 1 {
		t.Errorf("profiles の行 = %d, want 1", n)
	}
}

// 同意・ニックネーム・権限・タンクの状態を返す。
func TestAPI01_GetMe_ReflectsProfile(t *testing.T) {
	h := newHarness(t)
	u := h.newUser(poster("受け入れテスト一"), asAdmin())
	h.emptyTank(u)
	now := h.dbNow()

	r := h.as(u, api01GetMe.Method, api01GetMe.Path, nil)
	expectStatus(t, r, http.StatusOK)
	body := r.object(t)
	if body["role"] != "admin" {
		t.Errorf("role = %v, want admin", body["role"])
	}
	if body["nickname"] != "受け入れテスト一" {
		t.Error("nickname が設定した値と違います")
	}
	if body["guidelines_agreed"] != true {
		t.Errorf("guidelines_agreed = %v, want true", body["guidelines_agreed"])
	}
	o2, _ := body["o2"].(map[string]any)
	if o2["ready"] != false {
		t.Errorf("o2.ready = %v, want false（O2 を送った直後）", o2["ready"])
	}
	// タンクは 1 時間で満タンになる（docs/db.md の profiles）。
	assertNear(t, "o2.ready_at", parseTime(t, o2["ready_at"]), now.Add(time.Hour), time.Minute)
}

func TestAPI01_AgreeGuidelines(t *testing.T) {
	h := newHarness(t)
	u := h.newUser()

	expect2xx(t, h.as(u, api01Agree.Method, api01Agree.Path, nil))

	if n := h.count(`select count(*) from public.profiles
		where id = $1::uuid and guidelines_agreed_at is not null`, u.ID); n != 1 {
		t.Error("profiles.guidelines_agreed_at に同意した時刻が入っていません")
	}
	r := h.as(u, api01GetMe.Method, api01GetMe.Path, nil)
	expectStatus(t, r, http.StatusOK)
	if body := r.object(t); body["guidelines_agreed"] != true {
		t.Errorf("同意した後の guidelines_agreed = %v, want true", body["guidelines_agreed"])
	}
}

func TestAPI01_PatchNickname(t *testing.T) {
	h := newHarness(t)
	u := h.newUser(agreed())
	h.addSensitive("受け入れテスト二")

	// 前後の空白を除いて保存する。
	r := h.as(u, http.MethodPatch, "/v1/me", map[string]any{"nickname": "  受け入れテスト二  "})
	expectStatus(t, r, http.StatusOK)
	body := r.object(t)
	assertKeysPresent(t, body, meStateKeys...) // GET /v1/me と同じ形
	if body["nickname"] != "受け入れテスト二" {
		t.Error("レスポンスの nickname が、前後の空白を除いた値になっていません")
	}
	var saved string
	if err := h.queryRow(`select nickname from public.profiles where id = $1::uuid`, u.ID).Scan(&saved); err != nil {
		t.Fatalf("profiles.nickname を読めません: %v", err)
	}
	if saved != "受け入れテスト二" {
		t.Error("profiles.nickname が、前後の空白を除いた値になっていません")
	}
}

func TestAPI01_PatchNickname_Length(t *testing.T) {
	h := newHarness(t)
	u := h.newUser(agreed())

	maxName := strings.Repeat("あ", nicknameMaxRunes)
	expectStatus(t, h.as(u, http.MethodPatch, "/v1/me", map[string]any{"nickname": maxName}), http.StatusOK)
	expectStatus(t, h.as(u, http.MethodPatch, "/v1/me", map[string]any{"nickname": "あ"}), http.StatusOK)

	invalid := []struct {
		name string
		body map[string]any
	}{
		{"空", map[string]any{"nickname": ""}},
		{"空白だけ", map[string]any{"nickname": "   "}},
		{"上限を超える", map[string]any{"nickname": strings.Repeat("あ", nicknameMaxRunes+1)}},
		{"nickname がない", map[string]any{}},
	}
	for _, c := range invalid {
		t.Run(c.name, func(t *testing.T) {
			expectProblem(t, h.as(u, http.MethodPatch, "/v1/me", c.body), problem.InvalidRequest)
		})
	}
	// 断られたときは、前の値のまま。
	var saved string
	if err := h.queryRow(`select nickname from public.profiles where id = $1::uuid`, u.ID).Scan(&saved); err != nil {
		t.Fatalf("profiles.nickname を読めません: %v", err)
	}
	if saved != "あ" {
		t.Error("断られたリクエストで profiles.nickname が変わりました")
	}
}

// 他の人と同じニックネームも使える。
func TestAPI01_PatchNickname_Duplicate(t *testing.T) {
	h := newHarness(t)
	h.newUser(poster("受け入れテスト同名"))
	u := h.newUser(agreed())

	expectStatus(t, h.as(u, http.MethodPatch, "/v1/me", map[string]any{"nickname": "受け入れテスト同名"}), http.StatusOK)
}

// ニックネームを変えても、過去の Drop の表示名は変わらない。
func TestAPI01_PatchNickname_KeepsDisplayName(t *testing.T) {
	h := newHarness(t)
	u := h.newUser(poster("受け入れテスト旧名"))
	dropID := h.insertDrop(dropSpec{Author: u, DisplayName: "受け入れテスト旧名"})

	expectStatus(t, h.as(u, http.MethodPatch, "/v1/me", map[string]any{"nickname": "受け入れテスト新名"}), http.StatusOK)

	var displayName string
	if err := h.queryRow(`select display_name from public.drops where id = $1::uuid`, dropID).Scan(&displayName); err != nil {
		t.Fatalf("drops.display_name を読めません: %v", err)
	}
	if displayName != "受け入れテスト旧名" {
		t.Error("ニックネームの変更で、過去の Drop の display_name が変わりました")
	}
}
