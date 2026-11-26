//go:build acceptance

package acceptance

// API-06: 自分の Drop（docs/api/v1/me.md の GET /v1/me/drops、docs/api/v1/drops.md の DELETE /v1/drops/{id}）
//   GET    /v1/me/drops
//   DELETE /v1/drops/{id}

import (
	"net/http"
	"testing"
	"time"

	"github.com/chrom9103/air-drop/backend/internal/problem"
)

var (
	api06List   = endpoint{Method: http.MethodGet, Path: "/v1/me/drops"}
	api06Delete = endpoint{Method: http.MethodDelete, Path: "/v1/drops/{id}"}
)

// listItemKeys は、GET /v1/me/drops・GET /v1/me/catches の各項目に共通の項目。
var listItemKeys = []string{"id", "expires_at", "display_name", "preview", "display_position", "in_range"}

// listItems は、一覧のレスポンスの items を、ID の順のまま返す。
func listItems(t *testing.T, r response) []map[string]any {
	t.Helper()
	var body struct {
		Items []map[string]any `json:"items"`
	}
	r.decode(t, &body)
	if body.Items == nil {
		t.Fatal("items がありません（空でも [] を返す）")
	}
	return body.Items
}

// itemIDs は、一覧の項目の ID を順に返す。
func itemIDs(items []map[string]any) []string {
	ids := make([]string, 0, len(items))
	for _, it := range items {
		id, _ := it["id"].(string)
		ids = append(ids, id)
	}
	return ids
}

// assertIDs は、一覧の ID の並びが want と同じであることを確かめる。
func assertIDs(t *testing.T, got []string, want ...string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("一覧の件数 = %d, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("一覧の %d 番目が違います（残り寿命が短い順に並べる）", i)
		}
	}
}

// byID は、一覧の項目を ID で引けるようにする。
func byID(items []map[string]any) map[string]map[string]any {
	m := map[string]map[string]any{}
	for _, it := range items {
		id, _ := it["id"].(string)
		m[id] = it
	}
	return m
}

func TestAPI06_OpenAPI(t *testing.T) {
	checkInOpenAPI(t, api06List, api06Delete)
}

func TestAPI06_Auth(t *testing.T) {
	h := newHarness(t)
	author := h.newUser(poster("受け入れテスト作者"))
	id := h.insertDrop(dropSpec{Author: author})
	eps := []endpoint{api06List, {Method: http.MethodDelete, Path: dropPath(id)}}
	checkAuthRequired(t, h, eps...)
	checkGuidelinesRequired(t, h, eps...)
}

func TestAPI06_ListMyDrops(t *testing.T) {
	h := newHarness(t)
	me := h.newUser(poster("受け入れテスト自分"))
	other := h.newUser(poster("受け入れテスト他人"))
	image := storagePath(me, "webp")

	twoHours := h.insertDrop(dropSpec{Author: me, BodyText: "受け入れテストの二時間", ExpiresIn: 2 * time.Hour})
	oneHourHidden := h.insertDrop(dropSpec{Author: me, ExpiresIn: time.Hour, Hidden: true})
	fiveHoursImage := h.insertDrop(dropSpec{Author: me, ImagePath: image, ExpiresIn: 5 * time.Hour,
		At: campusCenter.north(50), DisplayAt: campusCenter.north(52)})
	h.insertDrop(dropSpec{Author: me, ExpiresIn: -time.Minute}) // 寿命が尽きた
	h.insertDrop(dropSpec{Author: other})                       // 他人の Drop

	r := h.as(me, http.MethodGet, "/v1/me/drops", nil)
	expectStatus(t, r, http.StatusOK)
	assertNoLeak(t, r, campusCenter, campusCenter.north(50))
	items := listItems(t, r)
	// 表示中で寿命が残っているものだけを、残り寿命が短い順に返す。非表示のものは返さない（D1 に出さない。#225）。
	assertIDs(t, itemIDs(items), twoHours, fiveHoursImage)

	m := byID(items)
	if _, ok := m[oneHourHidden]; ok {
		t.Error("非表示の Drop を返しています")
	}
	for _, it := range items {
		assertKeysPresent(t, it, listItemKeys...)
		// 非表示の Drop を返さないので、status は持たない。
		if _, ok := it["status"]; ok {
			t.Error("項目に status が含まれています")
		}
		// 位置を渡さなければ in_range は null。
		if it["in_range"] != nil {
			t.Errorf("位置を渡していないのに in_range = %v", it["in_range"])
		}
	}
	preview, _ := m[twoHours]["preview"].(map[string]any)
	if preview["text"] != "受け入れテストの二時間" || preview["has_image"] != false || preview["has_audio"] != false {
		t.Error("preview が Drop の中身と合いません")
	}
	preview, _ = m[fiveHoursImage]["preview"].(map[string]any)
	if preview["has_image"] != true {
		t.Error("画像付きの Drop の preview.has_image が true ではありません")
	}
	// display_position はぼかした位置（display_location）。
	dp, _ := m[fiveHoursImage]["display_position"].(map[string]any)
	if lat, _ := dp["lat"].(float64); !near(lat, campusCenter.north(52).Lat, 1e-7) {
		t.Error("display_position がぼかした位置ではありません")
	}
}

// 位置を渡すと、in_range に 25m（＋誤差）以内かを入れる。
func TestAPI06_ListMyDrops_InRange(t *testing.T) {
	h := newHarness(t)
	me := h.newUser(poster("受け入れテスト自分"))
	nearDrop := h.insertDrop(dropSpec{Author: me, At: campusCenter.north(10), ExpiresIn: time.Hour})
	farDrop := h.insertDrop(dropSpec{Author: me, At: campusCenter.north(100), ExpiresIn: 2 * time.Hour})

	r := h.as(me, http.MethodGet, "/v1/me/drops?"+campusCenter.at(5).query(), nil)
	expectStatus(t, r, http.StatusOK)
	m := byID(listItems(t, r))
	if m[nearDrop]["in_range"] != true {
		t.Errorf("10m 先の Drop の in_range = %v, want true", m[nearDrop]["in_range"])
	}
	if m[farDrop]["in_range"] != false {
		t.Errorf("100m 先の Drop の in_range = %v, want false", m[farDrop]["in_range"])
	}
}

func TestAPI06_DeleteMyDrop(t *testing.T) {
	h := newHarness(t)
	h.requireTable("storage_cleanup", "DB-09")
	me := h.newUser(poster("受け入れテスト自分"))
	catcher := h.newUser(agreed())
	image := storagePath(me, "webp")
	id := h.insertDrop(dropSpec{Author: me, ImagePath: image})
	h.insertCatch(catcher, id)

	expect2xx(t, h.as(me, http.MethodDelete, dropPath(id), nil))

	if h.dropExists(id) {
		t.Fatal("削除したのに drops の行が残っています")
	}
	if n := h.count(`select count(*) from public.drop_markers where drop_id = $1::uuid`, id); n != 0 {
		t.Error("drop_markers の行が残っています")
	}
	if n := h.count(`select count(*) from public.catches where drop_id = $1::uuid`, id); n != 0 {
		t.Error("catches の行が残っています")
	}
	// 画像のパスは storage_cleanup に残し、後で /internal/storage-cleanup が消す。
	if n := h.count(`select count(*) from public.storage_cleanup where path = $1`, image); n != 1 {
		t.Error("画像のパスが storage_cleanup に入っていません")
	}
	expectProblem(t, h.as(me, http.MethodGet, dropPath(id), nil), problem.NotFound)
}

// 他人の Drop は削除できない（403 forbidden）。
func TestAPI06_DeleteOthersDrop(t *testing.T) {
	h := newHarness(t)
	author := h.newUser(poster("受け入れテスト作者"))
	me := h.newUser(agreed())
	id := h.insertDrop(dropSpec{Author: author})
	h.insertCatch(me, id)

	expectProblem(t, h.as(me, http.MethodDelete, dropPath(id), nil), problem.Forbidden)
	if !h.dropExists(id) {
		t.Error("他人が削除できてしまいました")
	}
}

// near は、a と b の差が tolerance 以内かを返す。
func near(a, b, tolerance float64) bool {
	d := a - b
	return d >= -tolerance && d <= tolerance
}
