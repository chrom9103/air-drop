//go:build acceptance

package acceptance

// API-11: ファイル掃除の内部 API（docs/api/v1/internal.md）
//   POST /internal/storage-cleanup
//
// 利用者の JWT ではなく、共有の秘密鍵（INTERNAL_API_SECRET）で認証する。OpenAPI の仕様書には載せない。
// Storage のファイルの削除は、偽の Supabase（fakeSupabase）が受ける。
// 開発用 Supabase の storage_cleanup に他の行があれば、それも偽の Supabase に送られる（本物は消えない）。

import (
	"net/http"
	"slices"
	"testing"

	"github.com/chrom9103/air-drop/backend/internal/problem"
)

const api11Path = "/internal/storage-cleanup"

func TestAPI11_NotInOpenAPI(t *testing.T) {
	ops := openAPIOperations(t)
	if _, ok := ops[api11Path]; ok {
		t.Errorf("openapi.json に %s が載っています（内部 API は載せない）", api11Path)
	}
}

func TestAPI11_Auth(t *testing.T) {
	h := newHarness(t)
	u := h.newUser(poster("受け入れテスト利用者"), asAdmin())

	cases := []struct {
		name          string
		authorization string
	}{
		{"秘密鍵がない", ""},
		{"秘密鍵が違う", "Bearer wrong-" + testInternalAPISecret},
		{"Bearer が付いていない", testInternalAPISecret},
		{"利用者の JWT（管理者でも不可）", u.Bearer},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			expectProblem(t, h.do(http.MethodPost, api11Path, c.authorization, nil), problem.Unauthorized)
		})
	}
	if n := len(h.fake.DeletedObjects()); n != 0 {
		t.Errorf("認証に失敗したのに、ファイルを %d 個消しています", n)
	}
}

func TestAPI11_Cleanup(t *testing.T) {
	h := newHarness(t)
	h.requireTable("storage_cleanup", "DB-09")
	// 利用者がいないフォルダのパス（個人に結びつかない値）。
	paths := []string{newUUID() + "/" + newUUID() + ".webp", newUUID() + "/" + newUUID() + ".ogg"}
	for _, p := range paths {
		h.exec(`insert into public.storage_cleanup (path) values ($1)`, p)
	}

	expect2xx(t, h.do(http.MethodPost, api11Path, "Bearer "+testInternalAPISecret, nil))

	deleted := h.fake.DeletedObjects()
	for _, p := range paths {
		if !slices.Contains(deleted, p) {
			t.Error("storage_cleanup のファイルを Storage から消していません")
		}
		if n := h.count(`select count(*) from public.storage_cleanup where path = $1`, p); n != 0 {
			t.Error("消したファイルの storage_cleanup の行が残っています")
		}
	}
}
