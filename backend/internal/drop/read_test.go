package drop

import (
	"context"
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

// 拾う（POST /v1/drops/{id}/catch）の統合テスト。開発用 Supabase のトランザクションの中で動かし、最後にロールバックする。
// DATABASE_URL がなければ、手元では飛ばす（testutil.NewTx）。
// 位置の確認そのもの（誤差・キャンパス・速度の判定）は internal/location のテストが確かめるので、ここでは
// 拾う処理と組み合わせたときのこと（断ったら位置の記録も取り消すなど）だけを確かめる。

// テストで使う位置。実在の利用者の位置ではない。
// キャンパスの中の点は、supabase/data/campus-boundary.geojson の境界から 100m 以上内側にある（internal/location のテストと同じ）。
var campusCenter = location.Position{Lat: 35.5667, Lng: 139.4025, AccuracyM: 10}

// metersPerDegreeLat は、緯度1度あたりのおおよその距離（m）。テストの位置を北へずらすのに使う。
const metersPerDegreeLat = 111_320

// north は、p から北へ m メートルずらし、誤差を accuracyM にした位置を返す。
func north(p location.Position, m, accuracyM float64) location.Position {
	return location.Position{Lat: p.Lat + m/metersPerDegreeLat, Lng: p.Lng, AccuracyM: accuracyM}
}

// testBodyText は、テストの Drop の本文。
const testBodyText = "テストの本文"

// testDrop は、insertDrop で作る Drop。ゼロ値なら、campusCenter に置いた、本文だけの表示中の Drop（寿命 5 時間）。
type testDrop struct {
	author pgtype.UUID
	// at は正確な位置、displayAt はぼかした位置。displayAt がゼロ値なら at と同じにする。
	at, displayAt location.Position
	// expiresIn は、今から寿命が尽きるまで。ゼロ値なら 5 時間。負なら寿命が尽きている。
	expiresIn            time.Duration
	hidden               bool
	imagePath, audioPath string
	audioDurationMS      int32
}

// insertDrop は、d の Drop を tx に作り、その ID を返す。
func insertDrop(t *testing.T, tx pgx.Tx, d testDrop) uuid.UUID {
	t.Helper()
	if d.at == (location.Position{}) {
		d.at = campusCenter
	}
	if d.displayAt == (location.Position{}) {
		d.displayAt = d.at
	}
	if d.expiresIn == 0 {
		d.expiresIn = 5 * time.Hour
	}
	status := "active"
	if d.hidden {
		status = "hidden"
	}
	var image, audio pgtype.Text
	var duration pgtype.Int4
	if d.imagePath != "" {
		image = pgtype.Text{String: d.imagePath, Valid: true}
	}
	if d.audioPath != "" {
		audio = pgtype.Text{String: d.audioPath, Valid: true}
		duration = pgtype.Int4{Int32: d.audioDurationMS, Valid: true}
	}
	var id pgtype.UUID
	err := tx.QueryRow(context.Background(), `
		insert into public.drops (author_id, display_name, location, display_location, body_text,
		                          image_path, audio_path, audio_duration_ms, status, hidden_at, expires_at)
		values ($1, 'テストの名札',
		        extensions.st_setsrid(extensions.st_makepoint($2, $3), 4326)::extensions.geography,
		        extensions.st_setsrid(extensions.st_makepoint($4, $5), 4326)::extensions.geography,
		        $6, $7, $8, $9, $10, case when $10 = 'hidden' then now() end, $11)
		returning id`,
		d.author, d.at.Lng, d.at.Lat, d.displayAt.Lng, d.displayAt.Lat, testBodyText,
		image, audio, duration, status, time.Now().Add(d.expiresIn),
	).Scan(&id)
	if err != nil {
		t.Fatalf("insert drops: %v", err)
	}
	return id.Bytes
}

// requireCampus は、開発用 Supabase に campus の行があることを確かめる。ないと位置の確認がすべて out_of_campus になる。
func requireCampus(t *testing.T, tx pgx.Tx) {
	t.Helper()
	if count(t, tx, `select count(*) from public.campus`) == 0 {
		t.Fatal("開発用 Supabase に campus の行がありません（supabase/data/campus-boundary.geojson を投入してください）")
	}
}

// count は、件数を返す SQL を実行する。
func count(t *testing.T, tx pgx.Tx, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := tx.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	return n
}

// catches は、利用者 userID の拾った記録の件数を返す。
func catches(t *testing.T, tx pgx.Tx, userID uuid.UUID) int {
	t.Helper()
	return count(t, tx, `select count(*) from public.catches where user_id = $1`, userID)
}

// hasLastPosition は、利用者 userID の直前の位置（user_last_positions）が記録されているかを返す。
func hasLastPosition(t *testing.T, tx pgx.Tx, userID uuid.UUID) bool {
	t.Helper()
	return count(t, tx, `select count(*) from public.user_last_positions where user_id = $1`, userID) > 0
}

// fakeSigner は、読み取り用の署名付き URL の偽物。頼まれたパスを記録し、パスを含む決まった URL を返す。
type fakeSigner struct {
	requested []string
	calls     int
	err       error
}

func (f *fakeSigner) SignReadMany(_ context.Context, paths []string) (map[string]storage.SignedURL, error) {
	f.calls++
	f.requested = append(f.requested, paths...)
	if f.err != nil {
		return nil, f.err
	}
	out := make(map[string]storage.SignedURL, len(paths))
	for _, p := range paths {
		out[p] = storage.SignedURL{URL: signedURLFor(p)}
	}
	return out, nil
}

func signedURLFor(path string) string { return "https://storage.test/sign/" + path }

// catchFixture は、拾うテストの道具。利用者を1人作り、その利用者として拾うリクエストを送る。
type catchFixture struct {
	t      *testing.T
	tx     pgx.Tx
	signer *fakeSigner
	user   uuid.UUID
}

func newCatchFixture(t *testing.T) *catchFixture {
	t.Helper()
	tx := testutil.NewTx(t)
	requireCampus(t, tx)
	return &catchFixture{t: t, tx: tx, signer: &fakeSigner{}, user: testutil.CreateUser(t, tx).Bytes}
}

// newUser は、別の利用者（Drop の投稿者など）を作る。
func (f *catchFixture) newUser() pgtype.UUID {
	return testutil.CreateUser(f.t, f.tx)
}

// catch は、f.user として、Drop id を位置 pos で拾う。
func (f *catchFixture) catch(id uuid.UUID, pos location.Position) *httptest.ResponseRecorder {
	f.t.Helper()
	api := newTestAPI(f.t, f.tx, f.signer)
	return testutil.Send(f.t, api, testutil.Request{
		Method: http.MethodPost,
		Path:   "/v1/drops/" + id.String() + "/catch",
		Body:   testutil.JSON(f.t, map[string]any{"position": pos}),
		UserID: f.user,
	})
}

func TestCatch(t *testing.T) {
	f := newCatchFixture(t)
	id := insertDrop(t, f.tx, testDrop{author: f.newUser()})

	rec := f.catch(id, north(campusCenter, 10, 10))

	testutil.ExpectStatus(t, rec, http.StatusOK)
	body := testutil.DecodeJSON(t, rec)
	want := map[string]any{
		"id": id.String(), "body_text": testBodyText, "display_name": "テストの名札", "is_mine": false,
		"image_url": nil, "audio_url": nil, "audio_duration_ms": nil,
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
	f := newCatchFixture(t)
	id := insertDrop(t, f.tx, testDrop{author: f.newUser()})

	for range 2 {
		testutil.ExpectStatus(t, f.catch(id, campusCenter), http.StatusOK)
	}
	if n := catches(t, f.tx, f.user); n != 1 {
		t.Errorf("catches = %d, want 1", n)
	}
}

// 自分の Drop も拾える（中身を返す）が、拾った記録は作らない（D2 に載せない）。
func TestCatch_OwnDrop(t *testing.T) {
	f := newCatchFixture(t)
	id := insertDrop(t, f.tx, testDrop{author: pgtype.UUID{Bytes: f.user, Valid: true}})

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
			f := newCatchFixture(t)
			// ぼかした位置は拾う人の近く（北へ 35m）に置く。判定にぼかした位置を使うと、外側でも拾えてしまう。
			id := insertDrop(t, f.tx, testDrop{author: f.newUser(), displayAt: north(campusCenter, 35, 0)})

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
		drop func(f *catchFixture) uuid.UUID
	}{
		{"寿命が尽きた", func(f *catchFixture) uuid.UUID {
			return insertDrop(f.t, f.tx, testDrop{author: f.newUser(), expiresIn: -time.Minute})
		}},
		{"非表示", func(f *catchFixture) uuid.UUID {
			return insertDrop(f.t, f.tx, testDrop{author: f.newUser(), hidden: true})
		}},
		{"存在しない", func(*catchFixture) uuid.UUID { return uuid.New() }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newCatchFixture(t)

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
	f := newCatchFixture(t)
	id := insertDrop(t, f.tx, testDrop{author: f.newUser()})

	testutil.ExpectProblem(t, f.catch(id, north(campusCenter, 0, testLocation.MaxAccuracyM+1)), problem.LowAccuracy)
	if n := catches(t, f.tx, f.user); n != 0 {
		t.Errorf("catches = %d, want 0", n)
	}
}

// 画像・音声は、読み取り用の署名付き URL を1回の要求でまとめて発行して返す。
func TestCatch_Media(t *testing.T) {
	f := newCatchFixture(t)
	author := f.newUser()
	image := storage.NewObjectPath(author.Bytes, "webp")
	audio := storage.NewObjectPath(author.Bytes, "ogg")
	id := insertDrop(t, f.tx, testDrop{author: author, imagePath: image, audioPath: audio, audioDurationMS: 9000})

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
	f := newCatchFixture(t)
	author := f.newUser()
	id := insertDrop(t, f.tx, testDrop{author: author, imagePath: storage.NewObjectPath(author.Bytes, "webp")})
	f.signer.err = errors.New("storage is down")

	testutil.ExpectProblem(t, f.catch(id, campusCenter), problem.InternalError)
	if n := catches(t, f.tx, f.user); n != 1 {
		t.Errorf("catches = %d, want 1", n)
	}
}
