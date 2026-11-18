//go:build acceptance

package acceptance

// API-03: Drop を置く（docs/api/v1/drops.md の POST /v1/drops）
//   POST /v1/drops
//
// 投稿停止中（403 suspended）は F2（第2段階）なので確かめない。
// 移動速度の確認（422 position_rejected）は、仮のしきい値から十分離れた速度で確かめる（TestAPI03_SpeedCheck）。

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/chrom9103/air-drop/backend/internal/problem"
)

var api03Post = endpoint{Method: http.MethodPost, Path: "/v1/drops", Body: dropBody(campusCenter.at(12), "受け入れテストの本文")}

// dropBody は、本文だけの Drop を置くリクエストの本文を返す。
func dropBody(p position, text string) map[string]any {
	return map[string]any{
		"position":          p,
		"handle_name":       nil,
		"body_text":         text,
		"image_path":        nil,
		"audio_path":        nil,
		"audio_duration_ms": nil,
	}
}

func TestAPI03_OpenAPI(t *testing.T) {
	checkInOpenAPI(t, api03Post)
}

func TestAPI03_Auth(t *testing.T) {
	h := newHarness(t)
	checkAuthRequired(t, h, api03Post)
	checkGuidelinesRequired(t, h, api03Post)
}

// ニックネームが未設定のまま置こうとすると 403 nickname_required（API-01 の決まり）。
func TestAPI03_NicknameRequired(t *testing.T) {
	h := newHarness(t)
	u := h.newUser(agreed())

	expectProblem(t, h.withPosition(u, api03Post.Method, api03Post.Path, api03Post.Body), problem.NicknameRequired)
	if n := h.count(`select count(*) from public.drops where author_id = $1::uuid`, u.ID); n != 0 {
		t.Errorf("断ったのに Drop が %d 件できています", n)
	}
}

func TestAPI03_PostText(t *testing.T) {
	h := newHarness(t)
	u := h.newUser(poster("受け入れテスト投稿"))
	now := h.dbNow()
	at := campusCenter

	r := h.withPosition(u, http.MethodPost, "/v1/drops", dropBody(at.at(12), "受け入れテストの本文"))
	expectStatus(t, r, http.StatusCreated)
	body := r.object(t)
	assertKeysPresent(t, body, "id", "expires_at")
	assertNoLeak(t, r, at)
	id, _ := body["id"].(string)
	// 寿命は投稿時から 24 時間。
	assertNear(t, "expires_at", parseTime(t, body["expires_at"]), now.Add(24*time.Hour), time.Minute)

	var (
		authorID, displayName, bodyText, status string
		exactM, blurM                           float64
	)
	err := h.queryRow(`
		select author_id::text, display_name, body_text, status,
			extensions.st_distance(location, extensions.st_setsrid(extensions.st_makepoint($2, $3), 4326)::extensions.geography),
			extensions.st_distance(location, display_location)
		from public.drops where id = $1::uuid`, id, at.Lng, at.Lat,
	).Scan(&authorID, &displayName, &bodyText, &status, &exactM, &blurM)
	if err != nil {
		t.Fatalf("置いた Drop を読めません: %v", err)
	}
	if authorID != u.ID {
		t.Error("drops.author_id が投稿した人ではありません")
	}
	// ハンドルネームがなければ、投稿時点のニックネームを表示名にする。
	if displayName != "受け入れテスト投稿" {
		t.Error("drops.display_name が投稿時点のニックネームではありません")
	}
	if bodyText != "受け入れテストの本文" || status != "active" {
		t.Errorf("drops の本文か status が違います（status = %q）", status)
	}
	// location は送られてきた位置、display_location はぼかした位置（docs/db.md §4.6）。
	if exactM > 0.5 {
		t.Errorf("drops.location が送った位置から %.1fm ずれています", exactM)
	}
	if blurM > provisionalBlurMaxM+0.5 {
		t.Errorf("display_location が location から %.1fm 離れています（上限 %.0fm）", blurM, provisionalBlurMaxM)
	}

	// トリガーで光の粒ができ、直前の位置も記録される。
	if n := h.count(`select count(*) from public.drop_markers where drop_id = $1::uuid`, id); n != 1 {
		t.Errorf("drop_markers の行 = %d, want 1", n)
	}
	if n := h.count(`select count(*) from public.user_last_positions where user_id = $1::uuid`, u.ID); n != 1 {
		t.Errorf("user_last_positions の行 = %d, want 1（位置の確認を通したら更新する）", n)
	}
}

// ハンドルネームがあれば、それを表示名にする。
func TestAPI03_HandleName(t *testing.T) {
	h := newHarness(t)
	u := h.newUser(poster("受け入れテスト本名"))
	h.addSensitive("受け入れテスト別名")

	req := dropBody(campusCenter.at(12), "受け入れテストの本文")
	req["handle_name"] = "受け入れテスト別名"
	r := h.withPosition(u, http.MethodPost, "/v1/drops", req)
	expectStatus(t, r, http.StatusCreated)
	id, _ := r.object(t)["id"].(string)

	var displayName string
	if err := h.queryRow(`select display_name from public.drops where id = $1::uuid`, id).Scan(&displayName); err != nil {
		t.Fatalf("drops.display_name を読めません: %v", err)
	}
	if displayName != "受け入れテスト別名" {
		t.Error("drops.display_name がハンドルネームではありません")
	}
}

// 画像だけ・音声だけの Drop も置ける。パスは自分のフォルダのもの。
func TestAPI03_PostMedia(t *testing.T) {
	h := newHarness(t)
	u := h.newUser(poster("受け入れテスト写真"))

	image := storagePath(u, "webp")
	req := dropBody(campusCenter.at(12), "")
	req["body_text"] = nil
	req["image_path"] = image
	r := h.withPosition(u, http.MethodPost, "/v1/drops", req)
	expectStatus(t, r, http.StatusCreated)
	imageDrop, _ := r.object(t)["id"].(string)
	if n := h.count(`select count(*) from public.drops where id = $1::uuid and image_path = $2`, imageDrop, image); n != 1 {
		t.Error("drops.image_path に送ったパスが入っていません")
	}

	audio := storagePath(u, "ogg")
	req = dropBody(campusCenter.at(12), "")
	req["body_text"] = nil
	req["audio_path"] = audio
	req["audio_duration_ms"] = 15000
	r = h.withPosition(u, http.MethodPost, "/v1/drops", req)
	expectStatus(t, r, http.StatusCreated)
	audioDrop, _ := r.object(t)["id"].(string)
	if n := h.count(`select count(*) from public.drops
		where id = $1::uuid and audio_path = $2 and audio_duration_ms = 15000`, audioDrop, audio); n != 1 {
		t.Error("drops.audio_path・audio_duration_ms に送った値が入っていません")
	}
}

func TestAPI03_InvalidBody(t *testing.T) {
	h := newHarness(t)
	u := h.newUser(poster("受け入れテスト不正"))
	other := h.newUser(poster("受け入れテスト他人"))

	with := func(change func(map[string]any)) map[string]any {
		b := dropBody(campusCenter.at(12), "受け入れテストの本文")
		change(b)
		return b
	}
	cases := []struct {
		name string
		body map[string]any
		code problem.Code
	}{
		{"中身がない", with(func(b map[string]any) { b["body_text"] = nil }), problem.InvalidRequest},
		{"本文が空白だけ", with(func(b map[string]any) { b["body_text"] = "   " }), problem.InvalidRequest},
		{"本文が 141 字", with(func(b map[string]any) { b["body_text"] = strings.Repeat("あ", 141) }), problem.InvalidRequest},
		{"音声の長さがない", with(func(b map[string]any) { b["audio_path"] = storagePath(u, "ogg") }), problem.InvalidRequest},
		{"音声が 15 秒を超える", with(func(b map[string]any) {
			b["audio_path"] = storagePath(u, "ogg")
			b["audio_duration_ms"] = 15001
		}), problem.InvalidRequest},
		{"ハンドルネームが上限を超える", with(func(b map[string]any) {
			b["handle_name"] = strings.Repeat("あ", provisionalNicknameMaxRunes+1)
		}), problem.InvalidRequest},
		{"位置がない", with(func(b map[string]any) { delete(b, "position") }), problem.InvalidRequest},
		{"他人のフォルダの画像", with(func(b map[string]any) { b["image_path"] = storagePath(other, "webp") }), presumedForeignPathCode},
		{"他人のフォルダの音声", with(func(b map[string]any) {
			b["audio_path"] = storagePath(other, "ogg")
			b["audio_duration_ms"] = 5000
		}), presumedForeignPathCode},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			expectProblem(t, h.withPosition(u, http.MethodPost, "/v1/drops", c.body), c.code)
		})
	}

	// 140 字ちょうどは置ける。
	expectStatus(t, h.withPosition(u, http.MethodPost, "/v1/drops",
		dropBody(campusCenter.at(12), strings.Repeat("あ", 140))), http.StatusCreated)
	if n := h.count(`select count(*) from public.drops where author_id = $1::uuid`, u.ID); n != 1 {
		t.Errorf("Drop の数 = %d, want 1（断ったリクエストで Drop ができている）", n)
	}
}

// 位置の確認（docs/db.md §4.1）を通らなければ置けない。
func TestAPI03_PositionChecks(t *testing.T) {
	h := newHarness(t)
	u := h.newUser(poster("受け入れテスト位置"))

	cases := []struct {
		name string
		pos  position
		code problem.Code
	}{
		{"誤差が上限を超える", campusCenter.at(provisionalAccuracyLimitM + 10), problem.LowAccuracy},
		{"キャンパスの外", outsideCampus.at(10), problem.OutOfCampus},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			expectProblem(t, h.withPosition(u, http.MethodPost, "/v1/drops", dropBody(c.pos, "受け入れテストの本文")), c.code)
		})
	}
	if n := h.count(`select count(*) from public.drops where author_id = $1::uuid`, u.ID); n != 0 {
		t.Errorf("断ったのに Drop が %d 件できています", n)
	}
}

// 直前の位置から速すぎる移動は 422 position_rejected（docs/db.md §4.1 の 3）。直前の位置は更新しない。
// ふつうの速さなら置けて、直前の位置を今回の位置に更新する。
func TestAPI03_SpeedCheck(t *testing.T) {
	checkSpeedFixture(t)
	h := newHarness(t)
	u := h.newUser(poster("受け入れテスト速度"))
	body := dropBody(speedTo.at(speedAccuracyM), "受け入れテストの本文")

	h.setLastPosition(u, speedFrom, speedAccuracyM, time.Now())
	expectProblem(t, h.as(u, http.MethodPost, "/v1/drops", body), problem.PositionRejected)
	if n := h.count(`select count(*) from public.drops where author_id = $1::uuid`, u.ID); n != 0 {
		t.Errorf("断ったのに Drop が %d 件できています", n)
	}
	if !h.lastPositionIs(u, speedFrom) {
		t.Error("断ったのに、直前の位置が更新されています")
	}

	h.setLastPosition(u, speedFrom, speedAccuracyM, time.Now().Add(-speedSlowAgo))
	expectStatus(t, h.as(u, http.MethodPost, "/v1/drops", body), http.StatusCreated)
	if !h.lastPositionIs(u, speedTo) {
		t.Error("通ったのに、直前の位置が今回の位置に更新されていません")
	}
}
