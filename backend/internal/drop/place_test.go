package drop

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chrom9103/air-drop/backend/internal/location"
	"github.com/chrom9103/air-drop/backend/internal/problem"
	"github.com/chrom9103/air-drop/backend/internal/storage"
	"github.com/chrom9103/air-drop/backend/internal/testutil"
)

// 置く（POST /v1/drops）のテスト。
// ボディのルール（checkPlaceRequest）は DB を使わずに確かめる。置く処理は、開発用 Supabase のトランザクションの中で動かし、
// 最後にロールバックする（DATABASE_URL がなければ、手元では飛ばす。testutil.NewTx）。
// 位置の確認そのもの（誤差・キャンパス・速度の判定）は internal/location のテストが、ぼかし方は blur_test.go が確かめるので、
// ここでは置く処理と組み合わせたときのこと（断ったら Drop も位置の記録も残らない、ぼかした位置を保存するなど）だけを確かめる。

// testNickname は、newTestAPI の利用者のニックネーム。
const testNickname = "テスト投稿者"

func ptr[T any](v T) *T { return &v }

// TestCheckPlaceRequest は、タグで確かめられないボディのルールを確かめる。
func TestCheckPlaceRequest(t *testing.T) {
	me := uuid.New()
	other := uuid.New()
	image := storage.NewObjectPath(me, "webp")
	audio := storage.NewObjectPath(me, "ogg")

	valid := []struct {
		name string
		req  placeRequest
		want placeContent
	}{
		{"本文だけ", placeRequest{BodyText: ptr("本文")}, placeContent{bodyText: ptr("本文")}},
		{"本文は前後の空白も残す", placeRequest{BodyText: ptr(" 本文 ")}, placeContent{bodyText: ptr(" 本文 ")}},
		{"画像だけ", placeRequest{ImagePath: &image}, placeContent{imagePath: &image}},
		{"音声だけ", placeRequest{AudioPath: &audio, AudioDurationMs: ptr[int32](15000)},
			placeContent{audioPath: &audio, audioDurationMS: ptr[int32](15000)}},
		{"音声がないのに長さだけある（長さは捨てる）", placeRequest{BodyText: ptr("本文"), AudioDurationMs: ptr[int32](5000)},
			placeContent{bodyText: ptr("本文")}},
		{"ハンドルネームは前後の空白を除く", placeRequest{BodyText: ptr("本文"), HandleName: ptr("　別名 ")},
			placeContent{bodyText: ptr("本文"), handleName: ptr("別名")}},
		{"ハンドルネームが 16 字", placeRequest{BodyText: ptr("本文"), HandleName: ptr(strings.Repeat("あ", 16))},
			placeContent{bodyText: ptr("本文"), handleName: ptr(strings.Repeat("あ", 16))}},
	}
	for _, tt := range valid {
		t.Run(tt.name, func(t *testing.T) {
			got, err := checkPlaceRequest(tt.req, me)
			if err != nil {
				t.Fatalf("err = %v, want nil", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %s, want %s", describe(got), describe(tt.want))
			}
		})
	}

	invalid := []struct {
		name string
		req  placeRequest
	}{
		{"中身がない", placeRequest{}},
		{"ハンドルネームだけ", placeRequest{HandleName: ptr("別名")}},
		{"本文が空", placeRequest{BodyText: ptr("")}},
		{"本文が空白だけ", placeRequest{BodyText: ptr(" 　\n\t")}},
		{"本文が空白だけで画像がある", placeRequest{BodyText: ptr("  "), ImagePath: &image}},
		{"本文に U+0000", placeRequest{BodyText: ptr("本\x00文")}},
		{"音声の長さがない", placeRequest{AudioPath: &audio}},
		{"ハンドルネームが空", placeRequest{BodyText: ptr("本文"), HandleName: ptr("")}},
		{"ハンドルネームが空白だけ", placeRequest{BodyText: ptr("本文"), HandleName: ptr("   ")}},
		{"ハンドルネームが 17 字", placeRequest{BodyText: ptr("本文"), HandleName: ptr(strings.Repeat("あ", 17))}},
		{"他人のフォルダの画像", placeRequest{ImagePath: ptr(storage.NewObjectPath(other, "webp"))}},
		{"他人のフォルダの音声", placeRequest{AudioPath: ptr(storage.NewObjectPath(other, "ogg")), AudioDurationMs: ptr[int32](5000)}},
		{"画像のパスが空", placeRequest{BodyText: ptr("本文"), ImagePath: ptr("")}},
		{"画像のパスが上の階層", placeRequest{ImagePath: ptr(me.String() + "/../" + other.String() + "/x.webp")}},
	}
	for _, tt := range invalid {
		t.Run(tt.name, func(t *testing.T) {
			_, err := checkPlaceRequest(tt.req, me)
			if problemCode(err) != problem.InvalidRequest {
				t.Errorf("err = %v, want %s", err, problem.InvalidRequest)
			}
		})
	}
}

// problemCode は、err が problem のエラーならその code を返す。
func problemCode(err error) problem.Code {
	var e *problem.ApiError
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// describe は、placeContent を読める形にする（ポインターのままでは値が見えないため）。
func describe(c placeContent) string {
	s := func(p *string) string {
		if p == nil {
			return "nil"
		}
		return strconv.Quote(*p)
	}
	n := "nil"
	if c.audioDurationMS != nil {
		n = strconv.Itoa(int(*c.audioDurationMS))
	}
	return fmt.Sprintf("{handle_name:%s body_text:%s image_path:%s audio_path:%s audio_duration_ms:%s}",
		s(c.handleName), s(c.bodyText), s(c.imagePath), s(c.audioPath), n)
}

// placeFixture は、置くテストの道具。利用者を1人作り、その利用者として置くリクエストを送る。
type placeFixture struct {
	t    *testing.T
	tx   pgx.Tx
	user uuid.UUID
	now  time.Time
}

func newPlaceFixture(t *testing.T) *placeFixture {
	t.Helper()
	tx := testutil.NewTx(t)
	testutil.RequireCampus(t, tx)
	return &placeFixture{t: t, tx: tx, user: testutil.CreateUser(t, tx).Bytes, now: time.Now()}
}

// place は、f.user として、ボディ body（JSON の文字列）で Drop を置く。時刻は f.now に固定する。
func (f *placeFixture) place(body string) *httptest.ResponseRecorder {
	f.t.Helper()
	api := newTestAPIWith(f.t, f.tx, nil, func(h *Handler) { h.now = func() time.Time { return f.now } })
	return testutil.Send(f.t, api, testutil.Request{Method: http.MethodPost, Path: "/v1/drops", Body: body, UserID: f.user})
}

// placeJSON は、位置 pos と、ほかの項目 fields のボディを作る。
func (f *placeFixture) placeJSON(pos location.Position, fields map[string]any) *httptest.ResponseRecorder {
	f.t.Helper()
	body := map[string]any{"position": pos}
	for k, v := range fields {
		body[k] = v
	}
	return f.place(testutil.JSON(f.t, body))
}

// drops は、f.user が置いた Drop の件数を返す。
func (f *placeFixture) drops() int {
	f.t.Helper()
	return count(f.t, f.tx, `select count(*) from public.drops where author_id = $1`, f.user)
}

// placedDrop は、置いた Drop の行。
type placedDrop struct {
	authorID        uuid.UUID
	displayName     string
	bodyText        *string
	imagePath       *string
	audioPath       *string
	audioDurationMS *int32
	status          string
	expiresAt       time.Time
	// exactM は、location と送った位置 pos の距離（m）。blurM は、location と display_location の距離（m）。
	exactM, blurM float64
	markers       int
}

func (f *placeFixture) read(id string, pos location.Position) placedDrop {
	f.t.Helper()
	var d placedDrop
	err := f.tx.QueryRow(context.Background(), `
		select author_id, display_name, body_text, image_path, audio_path, audio_duration_ms, status, expires_at,
			extensions.st_distance(location, extensions.st_setsrid(extensions.st_makepoint($2, $3), 4326)::extensions.geography),
			extensions.st_distance(location, display_location),
			(select count(*) from public.drop_markers m where m.drop_id = d.id)
		from public.drops d where id = $1::uuid`, id, pos.Lng, pos.Lat,
	).Scan(&d.authorID, &d.displayName, &d.bodyText, &d.imagePath, &d.audioPath, &d.audioDurationMS, &d.status, &d.expiresAt,
		&d.exactM, &d.blurM, &d.markers)
	if err != nil {
		f.t.Fatalf("read drop: %v", err)
	}
	return d
}

func TestPlace(t *testing.T) {
	f := newPlaceFixture(t)
	pos := north(campusCenter, 10, 10)

	rec := f.placeJSON(pos, map[string]any{"body_text": "置いた本文"})

	testutil.ExpectStatus(t, rec, http.StatusCreated)
	body := testutil.DecodeJSON(t, rec)
	// $schema は Huma が足すリンクなので見ない（me_test.go と同じ）。投稿者の ID と正確な位置を返さないことを、キーの数で確かめる
	delete(body, "$schema")
	if len(body) != 2 {
		t.Errorf("response keys = %v, want id and expires_at only", body)
	}
	id, _ := body["id"].(string)
	rawExpiresAt, _ := body["expires_at"].(string)
	if !strings.HasSuffix(rawExpiresAt, "Z") {
		t.Errorf("expires_at = %q, want UTC（Z）", rawExpiresAt)
	}
	expiresAt, err := time.Parse(time.RFC3339, rawExpiresAt)
	if err != nil {
		t.Fatalf("expires_at = %v, want RFC 3339", body["expires_at"])
	}
	// 時刻は Go から渡す（f.now）。JSON の RFC 3339 は秒より細かい桁を持つが、DB はマイクロ秒までなので少しだけ許す
	if want := f.now.Add(24 * time.Hour); expiresAt.Sub(want).Abs() > time.Millisecond {
		t.Errorf("expires_at = %v, want %v（投稿時から 24 時間）", expiresAt, want)
	}

	d := f.read(id, pos)
	if d.authorID != f.user {
		t.Error("author_id が投稿した人ではありません")
	}
	if d.displayName != testNickname {
		t.Errorf("display_name = %q, want %q（ハンドルネームがなければ投稿時点のニックネーム）", d.displayName, testNickname)
	}
	if d.bodyText == nil || *d.bodyText != "置いた本文" || d.imagePath != nil || d.audioPath != nil || d.audioDurationMS != nil {
		t.Error("本文・画像・音声が送った値ではありません")
	}
	if d.status != "active" {
		t.Errorf("status = %q, want active", d.status)
	}
	if !d.expiresAt.Equal(expiresAt) {
		t.Errorf("drops.expires_at = %v, want %v（レスポンスと同じ）", d.expiresAt, expiresAt)
	}
	// location は送った位置、display_location はぼかした位置（docs/db.md §4.6）
	if d.exactM > 0.5 {
		t.Errorf("location が送った位置から %.2fm ずれています", d.exactM)
	}
	if d.blurM > testBlurRadiusM+0.5 {
		t.Errorf("display_location が location から %.2fm 離れています（上限 %dm）", d.blurM, testBlurRadiusM)
	}
	if d.markers != 1 {
		t.Errorf("drop_markers = %d, want 1（トリガーで作る）", d.markers)
	}
	if !hasLastPosition(t, f.tx, f.user) {
		t.Error("位置の確認を通ったのに、直前の位置が記録されていません")
	}
}

// ハンドルネームがあれば、前後の空白を除いて表示名にする。
func TestPlace_HandleName(t *testing.T) {
	f := newPlaceFixture(t)

	rec := f.placeJSON(campusCenter, map[string]any{"body_text": "本文", "handle_name": " 別名 "})

	testutil.ExpectStatus(t, rec, http.StatusCreated)
	id, _ := testutil.DecodeJSON(t, rec)["id"].(string)
	if got := f.read(id, campusCenter).displayName; got != "別名" {
		t.Errorf("display_name = %q, want %q", got, "別名")
	}
}

// 画像だけ・音声だけの Drop も置ける。
func TestPlace_Media(t *testing.T) {
	f := newPlaceFixture(t)
	image := storage.NewObjectPath(f.user, "webp")
	audio := storage.NewObjectPath(f.user, "ogg")

	rec := f.placeJSON(campusCenter, map[string]any{"image_path": image})
	testutil.ExpectStatus(t, rec, http.StatusCreated)
	id, _ := testutil.DecodeJSON(t, rec)["id"].(string)
	if d := f.read(id, campusCenter); d.imagePath == nil || *d.imagePath != image || d.bodyText != nil {
		t.Error("画像だけの Drop の行が送った値ではありません")
	}

	rec = f.placeJSON(campusCenter, map[string]any{"audio_path": audio, "audio_duration_ms": 15000})
	testutil.ExpectStatus(t, rec, http.StatusCreated)
	id, _ = testutil.DecodeJSON(t, rec)["id"].(string)
	if d := f.read(id, campusCenter); d.audioPath == nil || *d.audioPath != audio || d.audioDurationMS == nil || *d.audioDurationMS != 15000 {
		t.Error("音声だけの Drop の行が送った値ではありません")
	}
}

// position 以外の項目は、null でも省略しても置ける（docs/api/v1/drops.md）。
func TestPlace_OptionalFieldsAcceptNull(t *testing.T) {
	const pos = `"position":{"lat":35.5667,"lng":139.4025,"accuracy_m":10}`
	for name, body := range map[string]string{
		"null を明示": `{` + pos + `,"handle_name":null,"body_text":"本文","image_path":null,"audio_path":null,"audio_duration_ms":null}`,
		"省略":       `{` + pos + `,"body_text":"本文"}`,
	} {
		t.Run(name, func(t *testing.T) {
			testutil.ExpectStatus(t, newPlaceFixture(t).place(body), http.StatusCreated)
		})
	}
}

// ボディの誤りは 400 で、位置の確認より前に断る（Drop も位置の記録も残らない）。
func TestPlace_InvalidBody(t *testing.T) {
	f := newPlaceFixture(t)

	testutil.ExpectProblem(t, f.placeJSON(campusCenter, map[string]any{"body_text": "   "}), problem.InvalidRequest)
	testutil.ExpectProblem(t, f.placeJSON(campusCenter, map[string]any{
		"image_path": storage.NewObjectPath(uuid.New(), "webp"),
	}), problem.InvalidRequest)

	if n := f.drops(); n != 0 {
		t.Errorf("drops = %d, want 0", n)
	}
	if hasLastPosition(t, f.tx, f.user) {
		t.Error("ボディの誤りで断ったのに、直前の位置が記録されています")
	}
}

// 位置の確認を通らなければ置けない。Drop も位置の記録も残らない（ロールバックする）。
func TestPlace_PositionRejected(t *testing.T) {
	tests := []struct {
		name string
		pos  location.Position
		code problem.Code
	}{
		{"誤差が上限を超える", north(campusCenter, 0, testLocation.MaxAccuracyM+1), problem.LowAccuracy},
		{"キャンパスの外", location.Position{Lat: 35.0, Lng: 139.0, AccuracyM: 10}, problem.OutOfCampus},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newPlaceFixture(t)
			testutil.ExpectProblem(t, f.placeJSON(tt.pos, map[string]any{"body_text": "本文"}), tt.code)
			if n := f.drops(); n != 0 {
				t.Errorf("drops = %d, want 0", n)
			}
			if hasLastPosition(t, f.tx, f.user) {
				t.Error("断ったのに、直前の位置が記録されています")
			}
		})
	}
}
