//go:build acceptance

package acceptance

// API-10: アカウント削除（docs/api/v1/me.md の DELETE /v1/me）
//   DELETE /v1/me
//
// ガイドラインに未同意の利用者も退会できる（#183 で決めた）。
// Supabase の管理 API による利用者の削除は、偽の Supabase（fakeSupabase）が受け、テストのトランザクションで
// auth.users の行を消す（連鎖削除でその人のデータが消える）。

import (
	"net/http"
	"slices"
	"testing"
)

var api10Delete = endpoint{Method: http.MethodDelete, Path: "/v1/me"}

func TestAPI10_OpenAPI(t *testing.T) {
	checkInOpenAPI(t, api10Delete)
}

func TestAPI10_Auth(t *testing.T) {
	h := newHarness(t)
	checkAuthRequired(t, h, api10Delete)
}

func TestAPI10_DeleteAccount(t *testing.T) {
	h := newHarness(t)
	me := h.newUser(poster("受け入れテスト退会"))
	other := h.newUser(poster("受け入れテスト残る"))
	image := storagePath(me, "webp")
	audio := storagePath(me, "ogg")
	myDrop := h.insertDrop(dropSpec{Author: me, ImagePath: image, AudioPath: audio, AudioDurationMS: 4000})
	othersDrop := h.insertDrop(dropSpec{Author: other})
	h.insertCatch(me, othersDrop)
	h.insertReport(othersDrop, me, "open")

	expect2xx(t, h.as(me, http.MethodDelete, "/v1/me", nil))

	// Supabase の管理 API で利用者を削除する。
	if !slices.Contains(h.fake.DeletedUsers(), me.ID) {
		t.Fatal("Supabase の管理 API で利用者を削除していません")
	}
	if n := h.count(`select count(*) from auth.users where id = $1::uuid`, me.ID); n != 0 {
		t.Error("auth.users の行が残っています")
	}
	if n := h.count(`select count(*) from public.profiles where id = $1::uuid`, me.ID); n != 0 {
		t.Error("profiles の行が残っています")
	}
	if h.dropExists(myDrop) {
		t.Error("自分の Drop が残っています")
	}
	if n := h.count(`select count(*) from public.catches where user_id = $1::uuid`, me.ID); n != 0 {
		t.Error("拾った記録が残っています")
	}
	if n := h.count(`select count(*) from public.reports where reporter_id = $1::uuid`, me.ID); n != 0 {
		t.Error("通報の記録が残っています")
	}

	// 画像・音声のファイルも消す。その場で Storage から消すか、storage_cleanup に入れて後で消す。
	for _, path := range []string{image, audio} {
		if slices.Contains(h.fake.DeletedObjects(), path) {
			continue
		}
		if h.storageCleanupHas(path) {
			continue
		}
		t.Errorf("ファイルを消していません（Storage からの削除も storage_cleanup への登録もない）")
	}

	// 他の人のデータは消えない。
	if !h.dropExists(othersDrop) {
		t.Error("他の人の Drop が消えています")
	}
	if n := h.count(`select count(*) from public.profiles where id = $1::uuid`, other.ID); n != 1 {
		t.Error("他の人の profiles が消えています")
	}
}

// storageCleanupHas は、storage_cleanup に path の行があるかを返す。テーブルがなければ false。
func (h *harness) storageCleanupHas(path string) bool {
	h.t.Helper()
	var exists bool
	if err := h.queryRow(`select to_regclass('public.storage_cleanup') is not null`).Scan(&exists); err != nil || !exists {
		return false
	}
	return h.count(`select count(*) from public.storage_cleanup where path = $1`, path) > 0
}

// ガイドラインに未同意の利用者も退会できる（#183）。
func TestAPI10_DeleteAccountUnagreed(t *testing.T) {
	h := newHarness(t)
	me := h.newUser()

	expect2xx(t, h.as(me, http.MethodDelete, "/v1/me", nil))

	if !slices.Contains(h.fake.DeletedUsers(), me.ID) {
		t.Fatal("Supabase の管理 API で利用者を削除していません")
	}
	if n := h.count(`select count(*) from auth.users where id = $1::uuid`, me.ID); n != 0 {
		t.Error("auth.users の行が残っています")
	}
	if n := h.count(`select count(*) from public.profiles where id = $1::uuid`, me.ID); n != 0 {
		t.Error("profiles の行が残っています")
	}
}
