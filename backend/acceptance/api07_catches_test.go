//go:build acceptance

package acceptance

// API-07: 拾った Drop（docs/api/v1/me.md の GET /v1/me/catches）
//   GET /v1/me/catches
//
// 拾った Drop が非表示になったときに一覧から消すかは、仕様に書かれていないので確かめない。

import (
	"net/http"
	"testing"
	"time"
)

var api07List = endpoint{Method: http.MethodGet, Path: "/v1/me/catches"}

func TestAPI07_OpenAPI(t *testing.T) {
	checkInOpenAPI(t, api07List)
}

func TestAPI07_Auth(t *testing.T) {
	h := newHarness(t)
	checkAuthRequired(t, h, api07List)
	checkGuidelinesRequired(t, h, api07List)
}

func TestAPI07_ListCatches(t *testing.T) {
	h := newHarness(t)
	author := h.newUser(poster("受け入れテスト作者"))
	me := h.newUser(agreed())

	threeHours := h.insertDrop(dropSpec{Author: author, BodyText: "受け入れテストの三時間",
		ImagePath: storagePath(author, "webp"), DisplayName: "受け入れテストの名札", ExpiresIn: 3 * time.Hour})
	oneHour := h.insertDrop(dropSpec{Author: author, AudioPath: storagePath(author, "ogg"), AudioDurationMS: 3000,
		ExpiresIn: time.Hour})
	expired := h.insertDrop(dropSpec{Author: author, ExpiresIn: -time.Minute})
	h.insertDrop(dropSpec{Author: author}) // 拾っていない
	for _, id := range []string{threeHours, oneHour, expired} {
		h.insertCatch(me, id)
	}

	r := h.as(me, http.MethodGet, "/v1/me/catches", nil)
	expectStatus(t, r, http.StatusOK)
	assertNoLeak(t, r, campusCenter)
	items := listItems(t, r)
	// 拾ったもののうち、寿命が残っているものだけを、残り寿命が短い順に返す。
	assertIDs(t, itemIDs(items), oneHour, threeHours)

	m := byID(items)
	for _, it := range items {
		assertKeysPresent(t, it, listItemKeys...)
		if it["in_range"] != nil {
			t.Errorf("位置を渡していないのに in_range = %v", it["in_range"])
		}
	}
	got := m[threeHours]
	if got["display_name"] != "受け入れテストの名札" {
		t.Error("display_name が Drop の表示名ではありません")
	}
	assertNear(t, "expires_at", parseTime(t, got["expires_at"]), h.dropExpiresAt(threeHours), time.Second)
	preview, _ := got["preview"].(map[string]any)
	if preview["text"] != "受け入れテストの三時間" || preview["has_image"] != true || preview["has_audio"] != false {
		t.Error("preview が Drop の中身と合いません")
	}
	preview, _ = m[oneHour]["preview"].(map[string]any)
	if preview["text"] != nil || preview["has_audio"] != true {
		t.Error("音声だけの Drop の preview が合いません（text は null、has_audio は true）")
	}
	dp, _ := got["display_position"].(map[string]any)
	if lat, _ := dp["lat"].(float64); !near(lat, campusCenter.north(3).Lat, 1e-7) {
		t.Error("display_position がぼかした位置ではありません")
	}
}

// 位置を渡すと、in_range に 25m（＋誤差）以内かを入れる。正確な位置は返さない。
func TestAPI07_ListCatches_InRange(t *testing.T) {
	h := newHarness(t)
	author := h.newUser(poster("受け入れテスト作者"))
	me := h.newUser(agreed())
	nearDrop := h.insertDrop(dropSpec{Author: author, At: campusCenter.north(10), ExpiresIn: time.Hour})
	farDrop := h.insertDrop(dropSpec{Author: author, At: campusCenter.north(100), ExpiresIn: 2 * time.Hour})
	h.insertCatch(me, nearDrop)
	h.insertCatch(me, farDrop)

	r := h.as(me, http.MethodGet, "/v1/me/catches?"+campusCenter.at(5).query(), nil)
	expectStatus(t, r, http.StatusOK)
	assertNoLeak(t, r, campusCenter.north(10), campusCenter.north(100))
	m := byID(listItems(t, r))
	if m[nearDrop]["in_range"] != true {
		t.Errorf("10m 先の Drop の in_range = %v, want true", m[nearDrop]["in_range"])
	}
	if m[farDrop]["in_range"] != false {
		t.Errorf("100m 先の Drop の in_range = %v, want false", m[farDrop]["in_range"])
	}
}

// 何も拾っていなければ、空の一覧を返す。
func TestAPI07_ListCatches_Empty(t *testing.T) {
	h := newHarness(t)
	me := h.newUser(agreed())

	r := h.as(me, http.MethodGet, "/v1/me/catches", nil)
	expectStatus(t, r, http.StatusOK)
	if items := listItems(t, r); len(items) != 0 {
		t.Errorf("items の件数 = %d, want 0", len(items))
	}
}
