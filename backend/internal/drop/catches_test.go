package drop

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chrom9103/air-drop/backend/internal/location"
	"github.com/chrom9103/air-drop/backend/internal/storage"
	"github.com/chrom9103/air-drop/backend/internal/testutil"
)

// 拾った Drop の一覧（GET /v1/me/catches）の統合テスト。開発用 Supabase のトランザクションの中で動かし、最後にロールバックする。
// DATABASE_URL がなければ、手元では飛ばす（testutil.NewTx）。
// 入力の形の誤り（位置の一部だけなど）は drop_test.go の TestInputValidation が確かめるので、ここでは書かない。

// catchesFixture は、拾った一覧のテストの道具。利用者を1人作り、時刻を now に固定して、その利用者として一覧を読む。
type catchesFixture struct {
	t    *testing.T
	tx   pgx.Tx
	user uuid.UUID
	now  time.Time
}

func newCatchesFixture(t *testing.T) *catchesFixture {
	t.Helper()
	tx := testutil.NewTx(t)
	testutil.RequireCampus(t, tx)
	return &catchesFixture{t: t, tx: tx, user: testutil.CreateUser(t, tx).Bytes, now: time.Now()}
}

// caughtDrop は、別の利用者の Drop を作り、f.user が拾った記録を入れる。
func (f *catchesFixture) caughtDrop(spec testutil.DropSpec) uuid.UUID {
	f.t.Helper()
	if !spec.Author.Valid {
		spec.Author = testutil.CreateUser(f.t, f.tx)
	}
	id := testutil.CreateDrop(f.t, f.tx, spec)
	insertCatch(f.t, f.tx, f.user, id)
	return id
}

// list は、f.user として拾った一覧を読む。pos が nil なら、クエリで位置を渡さない。
func (f *catchesFixture) list(pos *location.Position) *httptest.ResponseRecorder {
	f.t.Helper()
	return f.get("/v1/me/catches", pos)
}

// get は、f.user として一覧（path）を読む。自分の Drop の一覧（mine_test.go）でも使う。
func (f *catchesFixture) get(path string, pos *location.Position) *httptest.ResponseRecorder {
	f.t.Helper()
	if pos != nil {
		q := url.Values{}
		q.Set("lat", strconv.FormatFloat(pos.Lat, 'f', -1, 64))
		q.Set("lng", strconv.FormatFloat(pos.Lng, 'f', -1, 64))
		q.Set("accuracy_m", strconv.FormatFloat(pos.AccuracyM, 'f', -1, 64))
		path += "?" + q.Encode()
	}
	api := newTestAPIWith(f.t, f.tx, &fakeSigner{}, func(h *Handler) { h.now = func() time.Time { return f.now } })
	return testutil.Send(f.t, api, testutil.Request{Method: http.MethodGet, Path: path, UserID: f.user})
}

// listItems は、一覧のレスポンスの items を、ID ごとの項目と、並びどおりの ID にして返す。
func listItems(t *testing.T, rec *httptest.ResponseRecorder) (map[string]map[string]any, []string) {
	t.Helper()
	testutil.ExpectStatus(t, rec, http.StatusOK)
	raw, ok := testutil.DecodeJSON(t, rec)["items"].([]any)
	if !ok {
		t.Fatalf("items が配列ではありません: %s", rec.Body.String())
	}
	byID := make(map[string]map[string]any, len(raw))
	var ids []string
	for _, v := range raw {
		it, _ := v.(map[string]any)
		id, _ := it["id"].(string)
		byID[id] = it
		ids = append(ids, id)
	}
	return byID, ids
}

// 拾った Drop のうち、表示中で寿命が残っているものだけを、残り寿命が短い順に返す。
// 寿命が尽きた・拾った後に非表示になった・拾っていない・他人だけが拾った Drop は返さない。
func TestListCatches(t *testing.T) {
	f := newCatchesFixture(t)
	author := testutil.CreateUser(t, f.tx)
	threeHours := f.caughtDrop(testutil.DropSpec{Author: author, ExpiresIn: 3 * time.Hour,
		ImagePath: storage.NewObjectPath(author.Bytes, "webp")})
	oneHour := f.caughtDrop(testutil.DropSpec{Author: author, ExpiresIn: time.Hour})
	twoHours := f.caughtDrop(testutil.DropSpec{Author: author, ExpiresIn: 2 * time.Hour})
	f.caughtDrop(testutil.DropSpec{Author: author, ExpiresIn: -time.Minute})
	f.caughtDrop(testutil.DropSpec{Author: author, Hidden: true})
	testutil.CreateDrop(t, f.tx, testutil.DropSpec{Author: author}) // 拾っていない
	other := testutil.CreateUser(t, f.tx)
	othersCatch := testutil.CreateDrop(t, f.tx, testutil.DropSpec{Author: author})
	insertCatch(t, f.tx, other.Bytes, othersCatch) // 他人だけが拾った

	_, ids := listItems(t, f.list(nil))

	want := []string{oneHour.String(), twoHours.String(), threeHours.String()}
	if !slices.Equal(ids, want) {
		t.Errorf("ids = %v, want %v（拾った表示中の Drop を、残り寿命が短い順に）", ids, want)
	}
}

// 項目には、表示名・寿命・中身の見出し・ぼかした位置を入れる。投稿者の ID と正確な位置は返さない。
// 位置を渡さなければ、in_range は null。
func TestListCatches_Item(t *testing.T) {
	f := newCatchesFixture(t)
	author := testutil.CreateUser(t, f.tx)
	exactLat := testutil.CampusCenterLat + 50/float64(testutil.MetersPerDegreeLat)
	displayLat := exactLat + 3/float64(testutil.MetersPerDegreeLat)
	withImage := f.caughtDrop(testutil.DropSpec{Author: author, Lat: exactLat, Lng: testutil.CampusCenterLng,
		DisplayLat: displayLat, DisplayLng: testutil.CampusCenterLng, ImagePath: storage.NewObjectPath(author.Bytes, "webp")})
	audioOnly := f.caughtDrop(testutil.DropSpec{Author: author, AudioPath: storage.NewObjectPath(author.Bytes, "ogg"), AudioDurationMS: 3000})
	if _, err := f.tx.Exec(context.Background(), `update public.drops set body_text = null where id = $1`, audioOnly); err != nil {
		t.Fatalf("update body_text: %v", err)
	}

	rec := f.list(nil)
	items, _ := listItems(t, rec)

	for _, k := range []string{"author_id", "location", "user_id", "accuracy_m"} {
		if strings.Contains(rec.Body.String(), `"`+k+`"`) {
			t.Errorf("レスポンスに %s が含まれています", k)
		}
	}
	if strings.Contains(rec.Body.String(), strconv.FormatFloat(exactLat, 'f', -1, 64)) {
		t.Error("レスポンスに正確な位置が含まれています")
	}
	got := items[withImage.String()]
	if got["display_name"] != testutil.DropDisplayName {
		t.Errorf("display_name = %v, want %v", got["display_name"], testutil.DropDisplayName)
	}
	if got["in_range"] != nil {
		t.Errorf("位置を渡していないのに in_range = %v", got["in_range"])
	}
	if _, err := time.Parse(time.RFC3339, got["expires_at"].(string)); err != nil {
		t.Errorf("expires_at = %v, want RFC 3339", got["expires_at"])
	}
	preview, _ := got["preview"].(map[string]any)
	if preview["text"] != testutil.DropBodyText || preview["has_image"] != true || preview["has_audio"] != false {
		t.Errorf("preview = %v, want 本文あり・画像あり・音声なし", preview)
	}
	dp, _ := got["display_position"].(map[string]any)
	if lat, _ := dp["lat"].(float64); lat < displayLat-1e-7 || lat > displayLat+1e-7 {
		t.Errorf("display_position.lat = %v, want %v（ぼかした位置）", dp["lat"], displayLat)
	}
	preview, _ = items[audioOnly.String()]["preview"].(map[string]any)
	if preview["text"] != nil || preview["has_image"] != false || preview["has_audio"] != true {
		t.Errorf("preview = %v, want 本文なし（null）・音声あり", preview)
	}
}

// 位置を渡すと、in_range に、正確な位置との距離が 25m ＋ 誤差 以内かを入れる。
func TestListCatches_InRange(t *testing.T) {
	tests := []struct {
		name     string
		dropM    float64 // Drop の正確な位置（中央から北へ）
		accuracy float64 // 現在地（中央）の誤差
		want     bool
	}{
		{"10m 先", 10, 5, true},
		{"100m 先", 100, 5, false},
		{"30m 先・誤差 4m（29m より遠い）", 30, 4, false},
		{"30m 先・誤差 6m（31m 以内）", 30, 6, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newCatchesFixture(t)
			lat := testutil.CampusCenterLat + tt.dropM/float64(testutil.MetersPerDegreeLat)
			id := f.caughtDrop(testutil.DropSpec{Lat: lat, Lng: testutil.CampusCenterLng})

			pos := north(campusCenter, 0, tt.accuracy)
			items, _ := listItems(t, f.list(&pos))

			if got := items[id.String()]["in_range"]; got != tt.want {
				t.Errorf("in_range = %v, want %v", got, tt.want)
			}
		})
	}
}

// クエリの位置は in_range の判定にだけ使う。位置の確認を通さないので、誤差が上限を超えていても、
// キャンパスの外でも断らず、user_last_positions も記録しない。
func TestListCatches_NoPositionCheck(t *testing.T) {
	tests := []struct {
		name string
		pos  location.Position
	}{
		{"誤差が上限を超える", north(campusCenter, 0, testLocation.MaxAccuracyM+1)},
		{"キャンパスの外", location.Position{Lat: 0, Lng: 0, AccuracyM: 10}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newCatchesFixture(t)
			id := f.caughtDrop(testutil.DropSpec{})

			items, _ := listItems(t, f.list(&tt.pos))

			if _, ok := items[id.String()]; !ok {
				t.Error("拾った Drop が一覧にありません")
			}
			if hasLastPosition(t, f.tx, f.user) {
				t.Error("一覧のクエリの位置を、直前の位置として記録しています")
			}
		})
	}
}

// 何も拾っていなければ、items は空の配列（null ではない）。
func TestListCatches_Empty(t *testing.T) {
	f := newCatchesFixture(t)

	rec := f.list(nil)

	testutil.ExpectStatus(t, rec, http.StatusOK)
	if !strings.Contains(rec.Body.String(), `"items":[]`) {
		t.Errorf("body = %s, want items が空の配列", rec.Body.String())
	}
}
