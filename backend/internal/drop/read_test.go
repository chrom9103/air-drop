package drop

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chrom9103/air-drop/backend/internal/location"
	"github.com/chrom9103/air-drop/backend/internal/problem"
	"github.com/chrom9103/air-drop/backend/internal/storage"
	"github.com/chrom9103/air-drop/backend/internal/testutil"
)

// 拾う（POST /v1/drops/{id}/catch）と読む（GET /v1/drops/{id}）の統合テスト。開発用 Supabase のトランザクションの中で動かし、最後にロールバックする。
// 共通の道具（位置、偽の Storage、件数の確認）は fixtures_test.go にある。
// DATABASE_URL がなければ、手元では飛ばす（testutil.NewTx）。
// 位置の確認そのもの（誤差・キャンパス・速度の判定）は internal/location のテストが確かめるので、ここでは
// 拾う処理と組み合わせたときのこと（断ったら位置の記録も取り消すなど）だけを確かめる。

// readFixture は、拾う・読むテストの道具。利用者を1人作り、その利用者として拾う・読むリクエストを送る。
type readFixture struct {
	t      *testing.T
	tx     pgx.Tx
	signer *fakeSigner
	user   uuid.UUID
}

func newReadFixture(t *testing.T) *readFixture {
	t.Helper()
	tx := testutil.NewTx(t)
	testutil.RequireCampus(t, tx)
	return &readFixture{t: t, tx: tx, signer: &fakeSigner{}, user: testutil.CreateUser(t, tx).Bytes}
}

// newUser は、別の利用者（Drop の投稿者など）を作る。
func (f *readFixture) newUser() pgtype.UUID {
	return testutil.CreateUser(f.t, f.tx)
}

// catch は、f.user として、Drop id を位置 pos で拾う。
func (f *readFixture) catch(id uuid.UUID, pos location.Position) *httptest.ResponseRecorder {
	f.t.Helper()
	api := newTestAPI(f.t, f.tx, f.signer)
	return testutil.Send(f.t, api, testutil.Request{
		Method: http.MethodPost,
		Path:   "/v1/drops/" + id.String() + "/catch",
		Body:   testutil.JSON(f.t, map[string]any{"position": pos}),
		UserID: f.user,
	})
}

// get は、f.user として、Drop id を読む。
func (f *readFixture) get(id uuid.UUID) *httptest.ResponseRecorder {
	f.t.Helper()
	api := newTestAPI(f.t, f.tx, f.signer)
	return testutil.Send(f.t, api, testutil.Request{
		Method: http.MethodGet,
		Path:   "/v1/drops/" + id.String(),
		UserID: f.user,
	})
}

func TestCatch(t *testing.T) {
	f := newReadFixture(t)
	id := testutil.CreateDrop(t, f.tx, testutil.DropSpec{Author: f.newUser()})

	rec := f.catch(id, north(campusCenter, 10, 10))

	testutil.ExpectStatus(t, rec, http.StatusOK)
	body := testutil.DecodeJSON(t, rec)
	want := map[string]any{
		"id": id.String(), "body_text": testutil.DropBodyText, "display_name": testutil.DropDisplayName, "is_mine": false,
		"is_reported": false, "image_url": nil, "audio_url": nil, "audio_duration_ms": nil,
	}
	for k, v := range want {
		if body[k] != v {
			t.Errorf("%s = %v, want %v", k, body[k], v)
		}
	}
	if _, err := time.Parse(time.RFC3339, body["expires_at"].(string)); err != nil {
		t.Errorf("expires_at = %v, want RFC 3339", body["expires_at"])
	}
	if n := catches(t, f.tx, f.user); n != 1 {
		t.Errorf("catches = %d, want 1", n)
	}
	if f.signer.calls != 0 {
		t.Error("画像・音声がないのに、署名付き URL を頼んでいます")
	}
}

// もう一度拾っても、結果は変わらない（拾った記録は1件のまま）。
func TestCatch_Again(t *testing.T) {
	f := newReadFixture(t)
	id := testutil.CreateDrop(t, f.tx, testutil.DropSpec{Author: f.newUser()})

	for range 2 {
		testutil.ExpectStatus(t, f.catch(id, campusCenter), http.StatusOK)
	}
	if n := catches(t, f.tx, f.user); n != 1 {
		t.Errorf("catches = %d, want 1", n)
	}
}

// 自分の Drop も拾える（中身を返す）が、拾った記録は作らない（D2 に載せない）。
func TestCatch_OwnDrop(t *testing.T) {
	f := newReadFixture(t)
	id := testutil.CreateDrop(t, f.tx, testutil.DropSpec{Author: pgtype.UUID{Bytes: f.user, Valid: true}})

	rec := f.catch(id, campusCenter)

	testutil.ExpectStatus(t, rec, http.StatusOK)
	if got := testutil.DecodeJSON(t, rec)["is_mine"]; got != true {
		t.Errorf("is_mine = %v, want true", got)
	}
	if n := catches(t, f.tx, f.user); n != 0 {
		t.Errorf("catches = %d, want 0（自分の Drop は記録しない）", n)
	}
}

// 距離は、正確な位置との距離が 25m ＋ 誤差 以内かで判定する。遠ければ 422 out_of_range で、
// 拾った記録を作らず、位置の確認で記録した位置も取り消す。
func TestCatch_Range(t *testing.T) {
	tests := []struct {
		name string
		from location.Position
		want int
	}{
		{"25m ＋ 誤差 の内側", north(campusCenter, 40, 20), http.StatusOK},                 // 40m < 25 + 20
		{"25m ＋ 誤差 の外側", north(campusCenter, 40, 5), http.StatusUnprocessableEntity}, // 40m > 25 + 5
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newReadFixture(t)
			// ぼかした位置は拾う人の近く（北へ 35m）に置く。判定にぼかした位置を使うと、外側でも拾えてしまう。
			id := testutil.CreateDrop(t, f.tx, testutil.DropSpec{Author: f.newUser(), DisplayLat: north(campusCenter, 35, 0).Lat, DisplayLng: campusCenter.Lng})

			rec := f.catch(id, tt.from)

			if tt.want == http.StatusOK {
				testutil.ExpectStatus(t, rec, http.StatusOK)
				return
			}
			testutil.ExpectProblem(t, rec, problem.OutOfRange)
			if n := catches(t, f.tx, f.user); n != 0 {
				t.Errorf("catches = %d, want 0", n)
			}
			if hasLastPosition(t, f.tx, f.user) {
				t.Error("断ったのに、位置の確認で記録した位置が残っています（ロールバックしていない）")
			}
		})
	}
}

// 寿命が尽きた・非表示・存在しない Drop は 404 not_found（区別しない）。拾った記録も位置の記録も残さない。
func TestCatch_Unavailable(t *testing.T) {
	tests := []struct {
		name string
		drop func(f *readFixture) uuid.UUID
	}{
		{"寿命が尽きた", func(f *readFixture) uuid.UUID {
			return testutil.CreateDrop(f.t, f.tx, testutil.DropSpec{Author: f.newUser(), ExpiresIn: -time.Minute})
		}},
		{"非表示", func(f *readFixture) uuid.UUID {
			return testutil.CreateDrop(f.t, f.tx, testutil.DropSpec{Author: f.newUser(), Hidden: true})
		}},
		{"存在しない", func(*readFixture) uuid.UUID { return uuid.New() }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newReadFixture(t)

			testutil.ExpectProblem(t, f.catch(tt.drop(f), campusCenter), problem.NotFound)
			if n := catches(t, f.tx, f.user); n != 0 {
				t.Errorf("catches = %d, want 0", n)
			}
			if hasLastPosition(t, f.tx, f.user) {
				t.Error("断ったのに、位置の確認で記録した位置が残っています（ロールバックしていない）")
			}
		})
	}
}

// 位置の確認で断ったら、そのエラー（low_accuracy など）をそのまま返し、拾った記録を作らない。
func TestCatch_PositionRejected(t *testing.T) {
	f := newReadFixture(t)
	id := testutil.CreateDrop(t, f.tx, testutil.DropSpec{Author: f.newUser()})

	testutil.ExpectProblem(t, f.catch(id, north(campusCenter, 0, testLocation.MaxAccuracyM+1)), problem.LowAccuracy)
	if n := catches(t, f.tx, f.user); n != 0 {
		t.Errorf("catches = %d, want 0", n)
	}
}

// 画像・音声は、読み取り用の署名付き URL を1回の要求でまとめて発行して返す。
func TestCatch_Media(t *testing.T) {
	f := newReadFixture(t)
	author := f.newUser()
	image := storage.NewObjectPath(author.Bytes, "webp")
	audio := storage.NewObjectPath(author.Bytes, "ogg")
	id := testutil.CreateDrop(t, f.tx, testutil.DropSpec{Author: author, ImagePath: image, AudioPath: audio, AudioDurationMS: 9000})

	rec := f.catch(id, campusCenter)

	testutil.ExpectStatus(t, rec, http.StatusOK)
	body := testutil.DecodeJSON(t, rec)
	if body["image_url"] != signedURLFor(image) || body["audio_url"] != signedURLFor(audio) {
		t.Error("image_url・audio_url が、画像・音声の署名付き URL ではありません")
	}
	if body["audio_duration_ms"] != float64(9000) {
		t.Errorf("audio_duration_ms = %v, want 9000", body["audio_duration_ms"])
	}
	if f.signer.calls != 1 || !slices.Equal(f.signer.requested, []string{image, audio}) {
		t.Errorf("署名付き URL を、画像と音声の1回の要求で頼んでいません（%d 回）", f.signer.calls)
	}
}

// 署名付き URL を発行できなければ 500。拾った記録は残る（コミットした後で発行するため）が、
// もう一度拾っても結果は変わらないので、クライアントはやり直せる。
func TestCatch_SignError(t *testing.T) {
	f := newReadFixture(t)
	author := f.newUser()
	id := testutil.CreateDrop(t, f.tx, testutil.DropSpec{Author: author, ImagePath: storage.NewObjectPath(author.Bytes, "webp")})
	f.signer.err = errors.New("storage is down")

	testutil.ExpectProblem(t, f.catch(id, campusCenter), problem.InternalError)
	if n := catches(t, f.tx, f.user); n != 1 {
		t.Errorf("catches = %d, want 1", n)
	}
}

// 拾った他人の Drop は、位置を送らなくても読める。
func TestGet(t *testing.T) {
	f := newReadFixture(t)
	id := testutil.CreateDrop(t, f.tx, testutil.DropSpec{Author: f.newUser()})
	insertCatch(t, f.tx, f.user, id)

	rec := f.get(id)

	testutil.ExpectStatus(t, rec, http.StatusOK)
	body := testutil.DecodeJSON(t, rec)
	want := map[string]any{
		"id": id.String(), "body_text": testutil.DropBodyText, "display_name": testutil.DropDisplayName, "is_mine": false,
		"is_reported": false, "image_url": nil, "audio_url": nil, "audio_duration_ms": nil,
	}
	for k, v := range want {
		if body[k] != v {
			t.Errorf("%s = %v, want %v", k, body[k], v)
		}
	}
	if _, err := time.Parse(time.RFC3339, body["expires_at"].(string)); err != nil {
		t.Errorf("expires_at = %v, want RFC 3339", body["expires_at"])
	}
	if f.signer.calls != 0 {
		t.Error("画像・音声がないのに、署名付き URL を頼んでいます")
	}
}

// 自分が通報した Drop は is_reported が true。通報への対応の状態（status）は問わず、別の人の通報では true にしない（FE-19）。
func TestGet_IsReported(t *testing.T) {
	tests := []struct {
		name   string
		status string
		mine   bool
		want   bool
	}{
		{"自分の未対応の通報", "open", true, true},
		{"自分の通報で問題なし", "dismissed", true, true},
		{"別の人の通報だけ", "open", false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newReadFixture(t)
			id := testutil.CreateDrop(t, f.tx, testutil.DropSpec{Author: f.newUser()})
			insertCatch(t, f.tx, f.user, id)
			reporter := f.newUser().Bytes
			if tt.mine {
				reporter = f.user
			}
			insertReport(t, f.tx, reporter, id, tt.status)

			rec := f.get(id)

			testutil.ExpectStatus(t, rec, http.StatusOK)
			if got := testutil.DecodeJSON(t, rec)["is_reported"]; got != tt.want {
				t.Errorf("is_reported = %v, want %v", got, tt.want)
			}
		})
	}
}

// 拾ったときの応答にも is_reported を返す（もう一度拾ったとき、通報済みなら true）。
func TestCatch_IsReported(t *testing.T) {
	f := newReadFixture(t)
	id := testutil.CreateDrop(t, f.tx, testutil.DropSpec{Author: f.newUser()})
	insertCatch(t, f.tx, f.user, id)
	insertReport(t, f.tx, f.user, id, "open")

	rec := f.catch(id, campusCenter)

	testutil.ExpectStatus(t, rec, http.StatusOK)
	if got := testutil.DecodeJSON(t, rec)["is_reported"]; got != true {
		t.Errorf("is_reported = %v, want true", got)
	}
}

// 拾っていない他人の Drop は 404 not_found（存在も明かさない）。
func TestGet_NotCaught(t *testing.T) {
	f := newReadFixture(t)
	id := testutil.CreateDrop(t, f.tx, testutil.DropSpec{Author: f.newUser()})
	// 別の利用者が拾っていても、自分が拾っていなければ読めない
	insertCatch(t, f.tx, f.newUser().Bytes, id)

	testutil.ExpectProblem(t, f.get(id), problem.NotFound)
}

// 自分の Drop は、拾わなくても読める。
func TestGet_OwnDrop(t *testing.T) {
	f := newReadFixture(t)
	id := testutil.CreateDrop(t, f.tx, testutil.DropSpec{Author: pgtype.UUID{Bytes: f.user, Valid: true}})

	rec := f.get(id)

	testutil.ExpectStatus(t, rec, http.StatusOK)
	if got := testutil.DecodeJSON(t, rec)["is_mine"]; got != true {
		t.Errorf("is_mine = %v, want true", got)
	}
}

// 拾った後でも、寿命が尽きた・非表示の Drop は 404 not_found。存在しない Drop も同じ。
// 非表示の自分の Drop を本人に見せるかは未決なので、決まるまでは本人にも 404 を返す。
func TestGet_Unavailable(t *testing.T) {
	tests := []struct {
		name string
		drop func(f *readFixture) uuid.UUID
	}{
		{"寿命が尽きた", func(f *readFixture) uuid.UUID {
			return caughtDrop(f, testutil.DropSpec{Author: f.newUser(), ExpiresIn: -time.Minute})
		}},
		{"非表示", func(f *readFixture) uuid.UUID {
			return caughtDrop(f, testutil.DropSpec{Author: f.newUser(), Hidden: true})
		}},
		{"寿命が尽きた自分の Drop", func(f *readFixture) uuid.UUID {
			return testutil.CreateDrop(f.t, f.tx, testutil.DropSpec{Author: pgtype.UUID{Bytes: f.user, Valid: true}, ExpiresIn: -time.Minute})
		}},
		{"非表示の自分の Drop", func(f *readFixture) uuid.UUID {
			return testutil.CreateDrop(f.t, f.tx, testutil.DropSpec{Author: pgtype.UUID{Bytes: f.user, Valid: true}, Hidden: true})
		}},
		{"存在しない", func(*readFixture) uuid.UUID { return uuid.New() }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newReadFixture(t)
			testutil.ExpectProblem(t, f.get(tt.drop(f)), problem.NotFound)
		})
	}
}

// caughtDrop は、spec の Drop を作り、f.user が拾った記録を入れて、その ID を返す。
func caughtDrop(f *readFixture, spec testutil.DropSpec) uuid.UUID {
	f.t.Helper()
	id := testutil.CreateDrop(f.t, f.tx, spec)
	insertCatch(f.t, f.tx, f.user, id)
	return id
}

// 画像・音声は、読み取り用の署名付き URL を1回の要求でまとめて発行して返す。
func TestGet_Media(t *testing.T) {
	f := newReadFixture(t)
	author := f.newUser()
	image := storage.NewObjectPath(author.Bytes, "webp")
	audio := storage.NewObjectPath(author.Bytes, "ogg")
	id := caughtDrop(f, testutil.DropSpec{Author: author, ImagePath: image, AudioPath: audio, AudioDurationMS: 9000})

	rec := f.get(id)

	testutil.ExpectStatus(t, rec, http.StatusOK)
	body := testutil.DecodeJSON(t, rec)
	if body["image_url"] != signedURLFor(image) || body["audio_url"] != signedURLFor(audio) {
		t.Error("image_url・audio_url が、画像・音声の署名付き URL ではありません")
	}
	if body["audio_duration_ms"] != float64(9000) {
		t.Errorf("audio_duration_ms = %v, want 9000", body["audio_duration_ms"])
	}
	if f.signer.calls != 1 || !slices.Equal(f.signer.requested, []string{image, audio}) {
		t.Errorf("署名付き URL を、画像と音声の1回の要求で頼んでいません（%d 回）", f.signer.calls)
	}
}

// 署名付き URL を発行できなければ 500。
func TestGet_SignError(t *testing.T) {
	f := newReadFixture(t)
	author := f.newUser()
	id := caughtDrop(f, testutil.DropSpec{Author: author, ImagePath: storage.NewObjectPath(author.Bytes, "webp")})
	f.signer.err = errors.New("storage is down")

	testutil.ExpectProblem(t, f.get(id), problem.InternalError)
}
