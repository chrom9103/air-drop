//go:build acceptance

package acceptance

// API-05: O2 を送る（docs/api/v1/drops.md、docs/db.md §4.3）
//   POST /v1/drops/{id}/o2
//
// 確かめないこと:
//   - 拾っていない他人の Drop には送れない（404）こと。テストでは、送る前に拾った記録を作っておく。internal/drop の統合テストで確かめる。
//   - 同時に 2 回送ったときに 1 回だけ成功するか（行ロック）。テストは 1 つのトランザクションの中で動くので、
//     同時のリクエストを再現できない。internal/drop の統合テスト（TestSendO2_Concurrent）で確かめる。
//   - 投稿停止中（403 suspended）。F2（第2段階）。

import (
	"net/http"
	"testing"
	"time"

	"github.com/chrom9103/air-drop/backend/internal/problem"
)

func o2Path(id string) string { return "/v1/drops/" + id + "/o2" }

var api05O2 = endpoint{Method: http.MethodPost, Path: "/v1/drops/{id}/o2"}

const o2Extension = 3 * time.Hour

func TestAPI05_OpenAPI(t *testing.T) {
	checkInOpenAPI(t, api05O2)
}

func TestAPI05_Auth(t *testing.T) {
	h := newHarness(t)
	author := h.newUser(poster("受け入れテスト作者"))
	id := h.insertDrop(dropSpec{Author: author})
	ep := endpoint{Method: http.MethodPost, Path: o2Path(id), Body: positionBody(campusCenter.at(10))}
	checkAuthRequired(t, h, ep)
	checkGuidelinesRequired(t, h, ep)
}

// tankUsed は、u のタンクが使われた（o2_last_used_at が入っている）かを返す。
func (h *harness) tankUsed(u user) bool {
	h.t.Helper()
	return h.count(`select count(*) from public.profiles where id = $1::uuid and o2_last_used_at is not null`, u.ID) == 1
}

func TestAPI05_SendO2(t *testing.T) {
	h := newHarness(t)
	author := h.newUser(poster("受け入れテスト作者"))
	sender := h.newUser(agreed())
	id := h.insertDrop(dropSpec{Author: author, ExpiresIn: 2 * time.Hour})
	h.insertCatch(sender, id)
	before := h.dropExpiresAt(id)
	now := h.dbNow()

	r := h.withPosition(sender, http.MethodPost, o2Path(id), positionBody(campusCenter.north(10).at(10)))
	expectStatus(t, r, http.StatusOK)
	body := r.object(t)
	assertKeysPresent(t, body, "expires_at", "o2")
	assertNoLeak(t, r, campusCenter)

	// 寿命が +3 時間延び、延びた後の寿命を返す。
	want := before.Add(o2Extension)
	assertNear(t, "expires_at", parseTime(t, body["expires_at"]), want, time.Second)
	assertNear(t, "drops.expires_at", h.dropExpiresAt(id), want, time.Second)

	// タンクは空になり、1 時間後に満タンになる。
	o2, _ := body["o2"].(map[string]any)
	if o2["ready"] != false {
		t.Errorf("o2.ready = %v, want false", o2["ready"])
	}
	assertNear(t, "o2.ready_at", parseTime(t, o2["ready_at"]), now.Add(time.Hour), time.Minute)
	if !h.tankUsed(sender) {
		t.Error("profiles.o2_last_used_at が入っていません")
	}

	var added int
	if err := h.queryRow(`select added_seconds from public.o2_events where user_id = $1::uuid and drop_id = $2::uuid`,
		sender.ID, id).Scan(&added); err != nil {
		t.Fatalf("o2_events の行を読めません: %v", err)
	}
	if added != int(o2Extension.Seconds()) {
		t.Errorf("o2_events.added_seconds = %d, want %d", added, int(o2Extension.Seconds()))
	}
	// 光の粒の大きさも変わる（トリガー）。
	var markerExpires time.Time
	if err := h.queryRow(`select expires_at from public.drop_markers where drop_id = $1::uuid`, id).Scan(&markerExpires); err != nil {
		t.Fatalf("drop_markers を読めません: %v", err)
	}
	assertNear(t, "drop_markers.expires_at", markerExpires, want, time.Second)
}

// タンクが満タンでなければ 409 tank_not_full。1 時間たてば送れる。
func TestAPI05_TankNotFull(t *testing.T) {
	h := newHarness(t)
	author := h.newUser(poster("受け入れテスト作者"))
	sender := h.newUser(agreed())
	id := h.insertDrop(dropSpec{Author: author})
	h.insertCatch(sender, id)
	before := h.dropExpiresAt(id)

	h.usedTankAgo(sender, 59*time.Minute)
	expectProblem(t, h.withPosition(sender, http.MethodPost, o2Path(id), positionBody(campusCenter.at(10))), problem.TankNotFull)
	assertNear(t, "断った後の drops.expires_at", h.dropExpiresAt(id), before, 0)

	h.usedTankAgo(sender, 61*time.Minute)
	expectStatus(t, h.withPosition(sender, http.MethodPost, o2Path(id), positionBody(campusCenter.at(10))), http.StatusOK)
}

// 自分の Drop にも送れる。
func TestAPI05_OwnDrop(t *testing.T) {
	h := newHarness(t)
	author := h.newUser(poster("受け入れテスト作者"))
	id := h.insertDrop(dropSpec{Author: author})

	expectStatus(t, h.withPosition(author, http.MethodPost, o2Path(id), positionBody(campusCenter.at(10))), http.StatusOK)
}

// 残り 7 日を超えた分は切り捨てる。
func TestAPI05_SevenDayCap(t *testing.T) {
	h := newHarness(t)
	author := h.newUser(poster("受け入れテスト作者"))
	sender := h.newUser(agreed())
	id := h.insertDrop(dropSpec{Author: author, ExpiresIn: 7*24*time.Hour - time.Hour})
	h.insertCatch(sender, id)
	now := h.dbNow()

	r := h.withPosition(sender, http.MethodPost, o2Path(id), positionBody(campusCenter.at(10)))
	expectStatus(t, r, http.StatusOK)
	cap7 := now.Add(7 * 24 * time.Hour)
	assertNear(t, "expires_at", parseTime(t, r.object(t)["expires_at"]), cap7, 5*time.Second)

	var added int
	if err := h.queryRow(`select added_seconds from public.o2_events where drop_id = $1::uuid`, id).Scan(&added); err != nil {
		t.Fatalf("o2_events の行を読めません: %v", err)
	}
	if added < 3600-5 || added > 3600+5 {
		t.Errorf("o2_events.added_seconds = %d, want 約 3600（切り捨てた後の秒数）", added)
	}
}

// 遠ければ 422 out_of_range。タンクは減らず、寿命も延びない。
func TestAPI05_OutOfRange(t *testing.T) {
	h := newHarness(t)
	author := h.newUser(poster("受け入れテスト作者"))
	sender := h.newUser(agreed())
	id := h.insertDrop(dropSpec{Author: author, DisplayAt: campusCenter.north(30)})
	h.insertCatch(sender, id)
	before := h.dropExpiresAt(id)

	expectProblem(t, h.withPosition(sender, http.MethodPost, o2Path(id), positionBody(campusCenter.north(40).at(5))), problem.OutOfRange)
	if h.tankUsed(sender) {
		t.Error("範囲外で断ったのに、タンクが減っています")
	}
	assertNear(t, "drops.expires_at", h.dropExpiresAt(id), before, 0)
	if n := h.count(`select count(*) from public.o2_events where drop_id = $1::uuid`, id); n != 0 {
		t.Errorf("断ったのに o2_events に %d 行あります", n)
	}
}

// 寿命が尽きた・非表示・存在しない Drop には送れない（404 not_found）。タンクは減らない。
func TestAPI05_Unavailable(t *testing.T) {
	h := newHarness(t)
	author := h.newUser(poster("受け入れテスト作者"))
	sender := h.newUser(agreed())

	// 対照：送れる Drop なら送れる（ルートがないときの 404 で、このテストが通らないようにする）。
	control := h.newUser(agreed())
	available := h.insertDrop(dropSpec{Author: author})
	h.insertCatch(control, available)
	expectStatus(t, h.withPosition(control, http.MethodPost, o2Path(available), positionBody(campusCenter.at(10))), http.StatusOK)

	ids := map[string]string{
		"寿命が尽きた": h.insertDrop(dropSpec{Author: author, ExpiresIn: -time.Minute}),
		"非表示":    h.insertDrop(dropSpec{Author: author, Hidden: true}),
		"存在しない":  newUUID(),
	}
	for name, id := range ids {
		t.Run(name, func(t *testing.T) {
			expectProblem(t, h.withPosition(sender, http.MethodPost, o2Path(id), positionBody(campusCenter.at(10))), problem.NotFound)
		})
	}
	if h.tankUsed(sender) {
		t.Error("送れなかったのに、タンクが減っています")
	}
}

func TestAPI05_PositionChecks(t *testing.T) {
	h := newHarness(t)
	author := h.newUser(poster("受け入れテスト作者"))
	sender := h.newUser(agreed())
	id := h.insertDrop(dropSpec{Author: author})
	h.insertCatch(sender, id)

	expectProblem(t, h.withPosition(sender, http.MethodPost, o2Path(id),
		positionBody(campusCenter.at(provisionalAccuracyLimitM+10))), problem.LowAccuracy)
	expectProblem(t, h.withPosition(sender, http.MethodPost, o2Path(id),
		positionBody(outsideCampus.at(10))), problem.OutOfCampus)
	if h.tankUsed(sender) {
		t.Error("位置の確認で断ったのに、タンクが減っています")
	}
}

// 直前の位置から速すぎる移動は 422 position_rejected（docs/db.md §4.1 の 3）。タンクは減らず、寿命も延びない。
func TestAPI05_SpeedCheck(t *testing.T) {
	checkSpeedFixture(t)
	h := newHarness(t)
	author := h.newUser(poster("受け入れテスト作者"))
	sender := h.newUser(agreed())
	id := h.insertDrop(dropSpec{Author: author, At: speedTo})
	h.insertCatch(sender, id)
	before := h.dropExpiresAt(id)
	body := positionBody(speedTo.at(speedAccuracyM))

	h.setLastPosition(sender, speedFrom, speedAccuracyM, time.Now())
	expectProblem(t, h.as(sender, http.MethodPost, o2Path(id), body), problem.PositionRejected)
	if h.tankUsed(sender) {
		t.Error("断ったのに、タンクが減っています")
	}
	assertNear(t, "drops.expires_at", h.dropExpiresAt(id), before, 0)
	if !h.lastPositionIs(sender, speedFrom) {
		t.Error("断ったのに、直前の位置が更新されています")
	}

	h.setLastPosition(sender, speedFrom, speedAccuracyM, time.Now().Add(-speedSlowAgo))
	expectStatus(t, h.as(sender, http.MethodPost, o2Path(id), body), http.StatusOK)
	if !h.lastPositionIs(sender, speedTo) {
		t.Error("通ったのに、直前の位置が今回の位置に更新されていません")
	}
}
