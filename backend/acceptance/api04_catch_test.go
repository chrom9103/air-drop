//go:build acceptance

package acceptance

// API-04: 拾う・読む（docs/api/v1/drops.md、docs/db.md §4.2）
//   POST /v1/drops/{id}/catch
//   GET  /v1/drops/{id}
//
// 自分の Drop が非表示になったときに投稿者本人へ中身を見せるかは未決なので、確かめない。

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/chrom9103/air-drop/backend/internal/problem"
)

func catchPath(id string) string { return "/v1/drops/" + id + "/catch" }
func dropPath(id string) string  { return "/v1/drops/" + id }

var (
	api04Catch = endpoint{Method: http.MethodPost, Path: "/v1/drops/{id}/catch"}
	api04Get   = endpoint{Method: http.MethodGet, Path: "/v1/drops/{id}"}
)

// dropViewKeys は、GET /v1/drops/{id} のレスポンスの項目。
var dropViewKeys = []string{"id", "body_text", "image_url", "audio_url", "audio_duration_ms", "expires_at", "display_name", "is_mine", "is_reported"}

// assertDropView は、Drop の中身のレスポンスの形を確かめる。投稿者の ID、正確な位置、作成日時、O2 の回数は返さない。
func assertDropView(t *testing.T, r response, id string, exact latLng) map[string]any {
	t.Helper()
	body := r.object(t)
	assertKeysPresent(t, body, dropViewKeys...)
	assertKeysAbsent(t, body, "created_at", "o2_count", "status", "image_path", "audio_path")
	assertNoLeak(t, r, exact)
	if body["id"] != id {
		t.Errorf("id = %v, want %s", body["id"], id)
	}
	return body
}

func TestAPI04_OpenAPI(t *testing.T) {
	checkInOpenAPI(t, api04Catch, api04Get)
}

func TestAPI04_Auth(t *testing.T) {
	h := newHarness(t)
	author := h.newUser(poster("受け入れテスト作者"))
	id := h.insertDrop(dropSpec{Author: author})
	eps := []endpoint{
		{Method: http.MethodPost, Path: catchPath(id), Body: positionBody(campusCenter.at(10))},
		{Method: http.MethodGet, Path: dropPath(id)},
	}
	checkAuthRequired(t, h, eps...)
	checkGuidelinesRequired(t, h, eps...)
}

func TestAPI04_Catch(t *testing.T) {
	h := newHarness(t)
	author := h.newUser(poster("受け入れテスト作者"))
	catcher := h.newUser(agreed())
	id := h.insertDrop(dropSpec{Author: author, DisplayName: "受け入れテストの名札", ExpiresIn: 5 * time.Hour})
	expiresAt := h.dropExpiresAt(id)

	r := h.withPosition(catcher, http.MethodPost, catchPath(id), positionBody(campusCenter.north(10).at(10)))
	expectStatus(t, r, http.StatusOK)
	body := assertDropView(t, r, id, campusCenter)
	if body["body_text"] != defaultBodyText {
		t.Error("body_text が Drop の本文ではありません")
	}
	if body["display_name"] != "受け入れテストの名札" {
		t.Error("display_name が Drop の表示名ではありません")
	}
	if body["is_mine"] != false {
		t.Errorf("is_mine = %v, want false", body["is_mine"])
	}
	if body["image_url"] != nil || body["audio_url"] != nil || body["audio_duration_ms"] != nil {
		t.Error("画像・音声がない Drop なのに、image_url・audio_url・audio_duration_ms が null ではありません")
	}
	assertNear(t, "expires_at", parseTime(t, body["expires_at"]), expiresAt, time.Second)

	countCatches := func() int {
		return h.count(`select count(*) from public.catches where user_id = $1::uuid and drop_id = $2::uuid`, catcher.ID, id)
	}
	if n := countCatches(); n != 1 {
		t.Fatalf("catches の行 = %d, want 1", n)
	}
	// もう一度拾っても、結果は変わらない。
	expectStatus(t, h.withPosition(catcher, http.MethodPost, catchPath(id), positionBody(campusCenter.north(10).at(10))), http.StatusOK)
	if n := countCatches(); n != 1 {
		t.Errorf("2 回拾った後の catches の行 = %d, want 1", n)
	}
}

// 距離は 25m ＋ 誤差 以内で判定する（docs/db.md §4.1 の 4）。正確な位置（location）で測る。
func TestAPI04_CatchRange(t *testing.T) {
	h := newHarness(t)
	author := h.newUser(poster("受け入れテスト作者"))
	catcher := h.newUser(agreed())
	// ぼかした位置は、拾う人から近い側（北へ 30m）に置く。判定に display_location を使うと拾えてしまう。
	id := h.insertDrop(dropSpec{Author: author, DisplayAt: campusCenter.north(30)})

	from := campusCenter.north(40)
	expectProblem(t, h.withPosition(catcher, http.MethodPost, catchPath(id), positionBody(from.at(5))), problem.OutOfRange)
	if n := h.count(`select count(*) from public.catches where user_id = $1::uuid`, catcher.ID); n != 0 {
		t.Fatalf("範囲外なのに catches に %d 行あります", n)
	}
	// 40m 先でも、誤差が 20m なら 25 ＋ 20 = 45m 以内なので拾える。
	expectStatus(t, h.withPosition(catcher, http.MethodPost, catchPath(id), positionBody(from.at(20))), http.StatusOK)
}

func TestAPI04_CatchPositionChecks(t *testing.T) {
	h := newHarness(t)
	author := h.newUser(poster("受け入れテスト作者"))
	catcher := h.newUser(agreed())
	id := h.insertDrop(dropSpec{Author: author})

	expectProblem(t, h.withPosition(catcher, http.MethodPost, catchPath(id),
		positionBody(campusCenter.at(provisionalAccuracyLimitM+10))), problem.LowAccuracy)
	expectProblem(t, h.withPosition(catcher, http.MethodPost, catchPath(id),
		positionBody(outsideCampus.at(10))), problem.OutOfCampus)
	expectProblem(t, h.withPosition(catcher, http.MethodPost, catchPath(id),
		map[string]any{}), problem.InvalidRequest)
}

// 寿命が尽きた・非表示・存在しない Drop は、拾うのも読むのも 404 not_found（区別しない）。
func TestAPI04_Unavailable(t *testing.T) {
	h := newHarness(t)
	author := h.newUser(poster("受け入れテスト作者"))
	catcher := h.newUser(agreed())

	// 対照：拾える Drop なら拾えて読める（ルートがないときの 404 で、このテストが通らないようにする）。
	control := h.newUser(agreed())
	available := h.insertDrop(dropSpec{Author: author})
	expectStatus(t, h.withPosition(control, http.MethodPost, catchPath(available), positionBody(campusCenter.at(10))), http.StatusOK)
	expectStatus(t, h.as(control, http.MethodGet, dropPath(available), nil), http.StatusOK)

	ids := map[string]string{
		"寿命が尽きた": h.insertDrop(dropSpec{Author: author, ExpiresIn: -time.Minute}),
		"非表示":    h.insertDrop(dropSpec{Author: author, Hidden: true}),
		"存在しない":  newUUID(),
	}
	for name, id := range ids {
		t.Run(name+"/拾う", func(t *testing.T) {
			expectProblem(t, h.withPosition(catcher, http.MethodPost, catchPath(id), positionBody(campusCenter.at(10))), problem.NotFound)
		})
		t.Run(name+"/読む", func(t *testing.T) {
			expectProblem(t, h.as(catcher, http.MethodGet, dropPath(id), nil), problem.NotFound)
		})
	}
	if n := h.count(`select count(*) from public.catches where user_id = $1::uuid`, catcher.ID); n != 0 {
		t.Errorf("拾えない Drop なのに catches に %d 行あります", n)
	}
}

func TestAPI04_Get(t *testing.T) {
	h := newHarness(t)
	author := h.newUser(poster("受け入れテスト作者"))
	reader := h.newUser(agreed())
	id := h.insertDrop(dropSpec{Author: author})

	// 拾っていない他人の Drop は 404（存在も明かさない）。
	expectProblem(t, h.as(reader, http.MethodGet, dropPath(id), nil), problem.NotFound)

	// 一度拾えば、位置を送らなくても（離れていても）読める。
	h.insertCatch(reader, id)
	r := h.as(reader, http.MethodGet, dropPath(id), nil)
	expectStatus(t, r, http.StatusOK)
	if body := assertDropView(t, r, id, campusCenter); body["is_mine"] != false {
		t.Errorf("拾った人の is_mine = %v, want false", body["is_mine"])
	}

	// 自分の Drop は拾わなくても読める。
	r = h.as(author, http.MethodGet, dropPath(id), nil)
	expectStatus(t, r, http.StatusOK)
	if body := assertDropView(t, r, id, campusCenter); body["is_mine"] != true {
		t.Errorf("投稿者の is_mine = %v, want true", body["is_mine"])
	}
}

// 拾った後でも、寿命が尽きたり非表示になったりしたら 404。
func TestAPI04_GetAfterGone(t *testing.T) {
	h := newHarness(t)
	author := h.newUser(poster("受け入れテスト作者"))
	reader := h.newUser(agreed())

	expired := h.insertDrop(dropSpec{Author: author})
	hidden := h.insertDrop(dropSpec{Author: author})
	h.insertCatch(reader, expired)
	h.insertCatch(reader, hidden)
	// 対照：寿命が残っていて表示中のうちは読める（ルートがないときの 404 で、このテストが通らないようにする）。
	expectStatus(t, h.as(reader, http.MethodGet, dropPath(expired), nil), http.StatusOK)
	expectStatus(t, h.as(reader, http.MethodGet, dropPath(hidden), nil), http.StatusOK)
	h.exec(`update public.drops set expires_at = now() - interval '1 minute' where id = $1::uuid`, expired)
	h.exec(`update public.drops set status = 'hidden', hidden_at = now() where id = $1::uuid`, hidden)

	expectProblem(t, h.as(reader, http.MethodGet, dropPath(expired), nil), problem.NotFound)
	expectProblem(t, h.as(reader, http.MethodGet, dropPath(hidden), nil), problem.NotFound)
}

// 画像・音声は、Supabase の Storage の署名付き URL で返す（Go を経由しない）。
func TestAPI04_GetMedia(t *testing.T) {
	h := newHarness(t)
	author := h.newUser(poster("受け入れテスト作者"))
	reader := h.newUser(agreed())
	image := storagePath(author, "webp")
	audio := storagePath(author, "ogg")
	id := h.insertDrop(dropSpec{Author: author, ImagePath: image, AudioPath: audio, AudioDurationMS: 9000})
	h.insertCatch(reader, id)

	r := h.as(reader, http.MethodGet, dropPath(id), nil)
	expectStatus(t, r, http.StatusOK)
	body := assertDropView(t, r, id, campusCenter)
	for _, key := range []string{"image_url", "audio_url"} {
		u, _ := body[key].(string)
		if !strings.HasPrefix(u, h.fake.StorageURL()) {
			t.Errorf("%s が Supabase の Storage の署名付き URL ではありません", key)
		}
	}
	if got, _ := body["audio_duration_ms"].(float64); got != 9000 {
		t.Errorf("audio_duration_ms = %v, want 9000", body["audio_duration_ms"])
	}
	signed := h.fake.ReadSigned()
	if !containsAll(signed, image, audio) {
		t.Error("Storage に、画像と音声の読み取り用の署名付き URL を頼んでいません")
	}
}

// containsAll は、values に want がすべて含まれるかを返す。
func containsAll(values []string, want ...string) bool {
	set := map[string]bool{}
	for _, v := range values {
		set[v] = true
	}
	for _, w := range want {
		if !set[w] {
			return false
		}
	}
	return true
}

// 直前の位置から速すぎる移動は 422 position_rejected（docs/db.md §4.1 の 3）。拾った記録も作らない。
func TestAPI04_SpeedCheck(t *testing.T) {
	checkSpeedFixture(t)
	h := newHarness(t)
	author := h.newUser(poster("受け入れテスト作者"))
	catcher := h.newUser(agreed())
	id := h.insertDrop(dropSpec{Author: author, At: speedTo})
	body := positionBody(speedTo.at(speedAccuracyM))

	h.setLastPosition(catcher, speedFrom, speedAccuracyM, time.Now())
	expectProblem(t, h.as(catcher, http.MethodPost, catchPath(id), body), problem.PositionRejected)
	if n := h.count(`select count(*) from public.catches where user_id = $1::uuid`, catcher.ID); n != 0 {
		t.Errorf("断ったのに catches に %d 行あります", n)
	}
	if !h.lastPositionIs(catcher, speedFrom) {
		t.Error("断ったのに、直前の位置が更新されています")
	}

	h.setLastPosition(catcher, speedFrom, speedAccuracyM, time.Now().Add(-speedSlowAgo))
	expectStatus(t, h.as(catcher, http.MethodPost, catchPath(id), body), http.StatusOK)
	if !h.lastPositionIs(catcher, speedTo) {
		t.Error("通ったのに、直前の位置が今回の位置に更新されていません")
	}
}
