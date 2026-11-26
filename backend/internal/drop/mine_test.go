package drop

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chrom9103/air-drop/backend/internal/database"
	"github.com/chrom9103/air-drop/backend/internal/location"
	"github.com/chrom9103/air-drop/backend/internal/problem"
	"github.com/chrom9103/air-drop/backend/internal/storage"
	"github.com/chrom9103/air-drop/backend/internal/testutil"
)

// 自分の Drop の一覧（GET /v1/me/drops）の統合テスト。開発用 Supabase のトランザクションの中で動かし、最後にロールバックする。
// DATABASE_URL がなければ、手元では飛ばす（testutil.NewTx）。
// 項目の形（DropListItem への変換）は拾った一覧と共通（view.go の listItem）なので、TestListCatches_Item で確かめる。
// ここでは、どの Drop を返すかと、in_range・位置の確認・空の一覧を確かめる。

const myDropsPath = "/v1/me/drops"

// myDrop は、f.user が置いた Drop を作る。
func (f *catchesFixture) myDrop(spec testutil.DropSpec) string {
	f.t.Helper()
	spec.Author = database.UUID(f.user)
	return testutil.CreateDrop(f.t, f.tx, spec).String()
}

// 自分が置いた Drop のうち、表示中で寿命が残っているものだけを、残り寿命が短い順に返す。
// 寿命が尽きた・非表示になった・他人の Drop は返さない。自分が拾った他人の Drop も返さない。
func TestListMyDrops(t *testing.T) {
	f := newCatchesFixture(t)
	threeHours := f.myDrop(testutil.DropSpec{ExpiresIn: 3 * time.Hour,
		ImagePath: storage.NewObjectPath(f.user, "webp")})
	oneHour := f.myDrop(testutil.DropSpec{ExpiresIn: time.Hour})
	twoHours := f.myDrop(testutil.DropSpec{ExpiresIn: 2 * time.Hour})
	f.myDrop(testutil.DropSpec{ExpiresIn: -time.Minute})
	hidden := f.myDrop(testutil.DropSpec{ExpiresIn: 30 * time.Minute, Hidden: true})
	other := testutil.CreateUser(t, f.tx)
	testutil.CreateDrop(t, f.tx, testutil.DropSpec{Author: other}) // 他人の Drop
	f.caughtDrop(testutil.DropSpec{Author: other})                 // 拾った他人の Drop

	rec := f.get(myDropsPath, nil)
	items, ids := listItems(t, rec)

	want := []string{oneHour, twoHours, threeHours}
	if !slices.Equal(ids, want) {
		t.Errorf("ids = %v, want %v（自分の表示中の Drop を、残り寿命が短い順に）", ids, want)
	}
	if _, ok := items[hidden]; ok {
		t.Error("非表示の Drop を返しています")
	}
	if strings.Contains(rec.Body.String(), `"status"`) {
		t.Error("項目に status が含まれています（非表示のものは返さないので持たない）")
	}
	if strings.Contains(rec.Body.String(), `"author_id"`) {
		t.Error("レスポンスに author_id が含まれています")
	}
}

// 位置を渡すと、in_range に、正確な位置との距離が 25m ＋ 誤差 以内かを入れる。渡さなければ null。
func TestListMyDrops_InRange(t *testing.T) {
	f := newCatchesFixture(t)
	nearID := f.myDrop(testutil.DropSpec{Lat: testutil.CampusCenterLat + 10/float64(testutil.MetersPerDegreeLat), Lng: testutil.CampusCenterLng})
	farID := f.myDrop(testutil.DropSpec{Lat: testutil.CampusCenterLat + 100/float64(testutil.MetersPerDegreeLat), Lng: testutil.CampusCenterLng})

	pos := north(campusCenter, 0, 5)
	items, _ := listItems(t, f.get(myDropsPath, &pos))
	if got := items[nearID]["in_range"]; got != true {
		t.Errorf("10m 先の in_range = %v, want true", got)
	}
	if got := items[farID]["in_range"]; got != false {
		t.Errorf("100m 先の in_range = %v, want false", got)
	}

	items, _ = listItems(t, f.get(myDropsPath, nil))
	if got := items[nearID]["in_range"]; got != nil {
		t.Errorf("位置を渡していないのに in_range = %v", got)
	}
}

// クエリの位置は in_range の判定にだけ使う。位置の確認を通さないので、キャンパスの外でも断らず、
// user_last_positions も記録しない。
func TestListMyDrops_NoPositionCheck(t *testing.T) {
	f := newCatchesFixture(t)
	id := f.myDrop(testutil.DropSpec{})

	pos := location.Position{Lat: 0, Lng: 0, AccuracyM: testLocation.MaxAccuracyM + 1}
	items, _ := listItems(t, f.get(myDropsPath, &pos))

	if _, ok := items[id]; !ok {
		t.Error("自分の Drop が一覧にありません")
	}
	if hasLastPosition(t, f.tx, f.user) {
		t.Error("一覧のクエリの位置を、直前の位置として記録しています")
	}
}

// 置いた Drop がなければ、items は空の配列（null ではない）。
func TestListMyDrops_Empty(t *testing.T) {
	f := newCatchesFixture(t)
	f.caughtDrop(testutil.DropSpec{}) // 拾った Drop は自分の Drop の一覧に入らない

	rec := f.get(myDropsPath, nil)

	testutil.ExpectStatus(t, rec, http.StatusOK)
	if !strings.Contains(rec.Body.String(), `"items":[]`) {
		t.Errorf("body = %s, want items が空の配列", rec.Body.String())
	}
}

// del は、f.user として Drop を消す。
func (f *catchesFixture) del(id string) *httptest.ResponseRecorder {
	f.t.Helper()
	api := newTestAPIWith(f.t, f.tx, &fakeSigner{}, func(h *Handler) { h.now = func() time.Time { return f.now } })
	return testutil.Send(f.t, api, testutil.Request{Method: http.MethodDelete, Path: "/v1/drops/" + id, UserID: f.user})
}

func dropExists(t *testing.T, tx pgx.Tx, id string) bool {
	t.Helper()
	return count(t, tx, `select count(*) from public.drops where id = $1::uuid`, id) > 0
}

// 自分の表示中の Drop を消すと 204 で本文なし。drops の行が消え、地図の粒・拾った記録は連鎖で消え、
// 画像・音声のパスは storage_cleanup に入る（DB-09 のトリガー）。
func TestDeleteMyDrop(t *testing.T) {
	f := newCatchesFixture(t)
	image := storage.NewObjectPath(f.user, "webp")
	audio := storage.NewObjectPath(f.user, "ogg")
	id := f.myDrop(testutil.DropSpec{ImagePath: image, AudioPath: audio, AudioDurationMS: 3000})
	catcher := testutil.CreateUser(t, f.tx)
	insertCatch(t, f.tx, catcher.Bytes, uuid.MustParse(id))

	rec := f.del(id)

	testutil.ExpectStatus(t, rec, http.StatusNoContent)
	if rec.Body.Len() != 0 {
		t.Errorf("body = %q, want 本文なし", rec.Body.String())
	}
	if dropExists(t, f.tx, id) {
		t.Fatal("drops の行が残っています")
	}
	if n := count(t, f.tx, `select count(*) from public.drop_markers where drop_id = $1::uuid`, id); n != 0 {
		t.Errorf("drop_markers = %d, want 0", n)
	}
	if n := count(t, f.tx, `select count(*) from public.catches where drop_id = $1::uuid`, id); n != 0 {
		t.Errorf("catches = %d, want 0", n)
	}
	for _, file := range []struct{ name, path string }{{"画像", image}, {"音声", audio}} {
		if n := count(t, f.tx, `select count(*) from public.storage_cleanup where path = $1`, file.path); n != 1 {
			t.Errorf("storage_cleanup に%sのパスが %d 件（want 1）", file.name, n)
		}
	}
}

// 消せない Drop は 403 forbidden で、行は残す。他人の Drop（拾っていても）、非表示になった自分の Drop、寿命が尽きた自分の Drop。
func TestDeleteMyDrop_Forbidden(t *testing.T) {
	tests := []struct {
		name string
		make func(f *catchesFixture) string
	}{
		{"他人の Drop", func(f *catchesFixture) string {
			return testutil.CreateDrop(f.t, f.tx, testutil.DropSpec{Author: testutil.CreateUser(f.t, f.tx)}).String()
		}},
		{"拾った他人の Drop", func(f *catchesFixture) string {
			return f.caughtDrop(testutil.DropSpec{}).String()
		}},
		{"非表示になった自分の Drop", func(f *catchesFixture) string {
			return f.myDrop(testutil.DropSpec{Hidden: true})
		}},
		{"寿命が尽きた自分の Drop", func(f *catchesFixture) string {
			return f.myDrop(testutil.DropSpec{ExpiresIn: -time.Minute})
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newCatchesFixture(t)
			id := tt.make(f)

			testutil.ExpectProblem(t, f.del(id), problem.Forbidden)
			if !dropExists(t, f.tx, id) {
				t.Error("消せない Drop の行が消えています")
			}
		})
	}
}

// 存在しない Drop は 404 not_found。
func TestDeleteMyDrop_NotFound(t *testing.T) {
	f := newCatchesFixture(t)

	testutil.ExpectProblem(t, f.del(uuid.NewString()), problem.NotFound)
}
