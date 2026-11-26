package drop

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chrom9103/air-drop/backend/internal/database/sqlcgen"
	"github.com/chrom9103/air-drop/backend/internal/location"
	"github.com/chrom9103/air-drop/backend/internal/problem"
	"github.com/chrom9103/air-drop/backend/internal/profile"
	"github.com/chrom9103/air-drop/backend/internal/testutil"
)

// O2 を送る（POST /v1/drops/{id}/o2）の統合テスト。開発用 Supabase のトランザクションの中で動かし、最後にロールバックする。
// 同時に2回送るテスト（TestSendO2_Concurrent）だけは、2つのトランザクションが要るのでデータをコミットし、最後に消す。
// DATABASE_URL がなければ、手元では飛ばす（testutil.NewTx）。
// 位置の確認そのもの（誤差・キャンパス・速度の判定）は internal/location のテストが確かめるので、ここでは書かない。

// o2Fixture は、O2 を送るテストの道具。利用者を1人作り、時刻を now に固定して、その利用者として送る。
type o2Fixture struct {
	t    *testing.T
	tx   pgx.Tx
	user uuid.UUID
	now  time.Time
}

func newO2Fixture(t *testing.T) *o2Fixture {
	t.Helper()
	tx := testutil.NewTx(t)
	testutil.RequireCampus(t, tx)
	return &o2Fixture{
		t:    t,
		tx:   tx,
		user: testutil.CreateUser(t, tx).Bytes,
		// DB の timestamptz はマイクロ秒までなので、比べられるようにそろえる
		now: time.Now().UTC().Truncate(time.Microsecond),
	}
}

// caughtDrop は、別の利用者の Drop を作り、f.user が拾った記録を入れる。
func (f *o2Fixture) caughtDrop(spec testutil.DropSpec) uuid.UUID {
	f.t.Helper()
	spec.Author = testutil.CreateUser(f.t, f.tx)
	id := testutil.CreateDrop(f.t, f.tx, spec)
	insertCatch(f.t, f.tx, f.user, id)
	return id
}

// send は、f.user として、時刻 f.now に、Drop id へ位置 pos から O2 を送る。
func (f *o2Fixture) send(id uuid.UUID, pos location.Position) *httptest.ResponseRecorder {
	f.t.Helper()
	api := newTestAPIWith(f.t, f.tx, &fakeSigner{}, func(h *Handler) { h.now = func() time.Time { return f.now } })
	return testutil.Send(f.t, api, testutil.Request{
		Method: http.MethodPost,
		Path:   "/v1/drops/" + id.String() + "/o2",
		Body:   testutil.JSON(f.t, map[string]any{"position": pos}),
		UserID: f.user,
	})
}

// useTank は、f.user が ago 前に O2 を送ったことにする。
func (f *o2Fixture) useTank(ago time.Duration) {
	f.t.Helper()
	if _, err := f.tx.Exec(context.Background(),
		`update public.profiles set o2_last_used_at = $2 where id = $1`, f.user, f.now.Add(-ago)); err != nil {
		f.t.Fatalf("update o2_last_used_at: %v", err)
	}
}

// tankUsedAt は、f.user が最後に O2 を送った時刻を返す。送ったことがなければ nil。
func (f *o2Fixture) tankUsedAt() *time.Time {
	f.t.Helper()
	var at pgtype.Timestamptz
	if err := f.tx.QueryRow(context.Background(),
		`select o2_last_used_at from public.profiles where id = $1`, f.user).Scan(&at); err != nil {
		f.t.Fatalf("select o2_last_used_at: %v", err)
	}
	if !at.Valid {
		return nil
	}
	return &at.Time
}

// expectUnchanged は、断ったリクエストで、寿命・タンク・O2 の記録・位置の記録が変わっていないことを確かめる。
func (f *o2Fixture) expectUnchanged(id uuid.UUID, beforeExpiresAt time.Time, beforeTank *time.Time) {
	f.t.Helper()
	if got := dropExpiresAt(f.t, f.tx, id); !got.Equal(beforeExpiresAt) {
		f.t.Errorf("expires_at = %v, want %v（断ったのに寿命が変わった）", got, beforeExpiresAt)
	}
	if got := f.tankUsedAt(); (got == nil) != (beforeTank == nil) || (got != nil && !got.Equal(*beforeTank)) {
		f.t.Errorf("o2_last_used_at = %v, want %v（断ったのにタンクが変わった）", got, beforeTank)
	}
	if n := o2Events(f.t, f.tx, id); n != 0 {
		f.t.Errorf("o2_events = %d, want 0", n)
	}
	if hasLastPosition(f.t, f.tx, f.user) {
		f.t.Error("断ったのに、位置の確認で記録した位置が残っています（ロールバックしていない）")
	}
}

// dropExpiresAt は、Drop id の寿命が尽きる時刻を返す。存在しなければゼロ値。
func dropExpiresAt(t *testing.T, db sqlcgen.DBTX, id uuid.UUID) time.Time {
	t.Helper()
	var at pgtype.Timestamptz
	err := db.QueryRow(context.Background(), `select expires_at from public.drops where id = $1`, id).Scan(&at)
	if err == pgx.ErrNoRows {
		return time.Time{}
	}
	if err != nil {
		t.Fatalf("select expires_at: %v", err)
	}
	return at.Time
}

// o2Events は、Drop id が受けた O2 の記録の件数を返す。
func o2Events(t *testing.T, db sqlcgen.DBTX, id uuid.UUID) int {
	t.Helper()
	var n int
	if err := db.QueryRow(context.Background(),
		`select count(*) from public.o2_events where drop_id = $1`, id).Scan(&n); err != nil {
		t.Fatalf("count o2_events: %v", err)
	}
	return n
}

// addedSeconds は、Drop id が受けた O2 で延びた秒数（1件だけのとき）を返す。
func addedSeconds(t *testing.T, tx pgx.Tx, id uuid.UUID) int {
	t.Helper()
	var s int
	if err := tx.QueryRow(context.Background(),
		`select added_seconds from public.o2_events where drop_id = $1`, id).Scan(&s); err != nil {
		t.Fatalf("select added_seconds: %v", err)
	}
	return s
}

// 拾った他人の Drop に送ると、寿命が 3 時間延び、タンクが空になり、延びた秒数を記録する。拾った記録は増やさない。
func TestSendO2(t *testing.T) {
	f := newO2Fixture(t)
	id := f.caughtDrop(testutil.DropSpec{ExpiresIn: 2 * time.Hour})
	before := dropExpiresAt(t, f.tx, id)

	rec := f.send(id, north(campusCenter, 10, 10))

	testutil.ExpectStatus(t, rec, http.StatusOK)
	body := testutil.DecodeJSON(t, rec)
	for _, k := range []string{"author_id", "location", "user_id", "accuracy_m"} {
		if _, ok := body[k]; ok {
			t.Errorf("レスポンスに %s が含まれています", k)
		}
	}
	wantExpires := before.Add(3 * time.Hour)
	if got := parseTime(t, body["expires_at"]); !got.Equal(wantExpires) {
		t.Errorf("expires_at = %v, want %v", got, wantExpires)
	}
	if got := dropExpiresAt(t, f.tx, id); !got.Equal(wantExpires) {
		t.Errorf("DB の expires_at = %v, want %v", got, wantExpires)
	}
	o2, _ := body["o2"].(map[string]any)
	if o2["ready"] != false {
		t.Errorf("o2.ready = %v, want false", o2["ready"])
	}
	if got, want := parseTime(t, o2["ready_at"]), f.now.Add(profile.TankRefill); !got.Equal(want) {
		t.Errorf("o2.ready_at = %v, want %v", got, want)
	}
	if got := f.tankUsedAt(); got == nil || !got.Equal(f.now) {
		t.Errorf("o2_last_used_at = %v, want %v", got, f.now)
	}
	if got := addedSeconds(t, f.tx, id); got != 10800 {
		t.Errorf("added_seconds = %d, want 10800", got)
	}
	if n := catches(t, f.tx, f.user); n != 1 {
		t.Errorf("catches = %d, want 1（O2 を送っても拾った記録は増やさない）", n)
	}
}

// 自分の Drop にも送れる。拾った記録は作らない。
func TestSendO2_OwnDrop(t *testing.T) {
	f := newO2Fixture(t)
	id := testutil.CreateDrop(t, f.tx, testutil.DropSpec{Author: pgtype.UUID{Bytes: f.user, Valid: true}})

	testutil.ExpectStatus(t, f.send(id, campusCenter), http.StatusOK)
	if n := o2Events(t, f.tx, id); n != 1 {
		t.Errorf("o2_events = %d, want 1", n)
	}
	if n := catches(t, f.tx, f.user); n != 0 {
		t.Errorf("catches = %d, want 0（O2 を送っても拾った記録は作らない）", n)
	}
}

// 拾っていない他人の Drop・寿命が尽きた・非表示・存在しない Drop は 404 not_found（区別しない）。
// タンク・寿命・位置の記録は変えない。
func TestSendO2_Unavailable(t *testing.T) {
	tests := []struct {
		name string
		drop func(f *o2Fixture) uuid.UUID
	}{
		{"拾っていない他人の Drop", func(f *o2Fixture) uuid.UUID {
			return testutil.CreateDrop(f.t, f.tx, testutil.DropSpec{Author: testutil.CreateUser(f.t, f.tx)})
		}},
		{"寿命が尽きた", func(f *o2Fixture) uuid.UUID {
			return f.caughtDrop(testutil.DropSpec{ExpiresIn: -time.Minute})
		}},
		{"非表示", func(f *o2Fixture) uuid.UUID {
			return f.caughtDrop(testutil.DropSpec{Hidden: true})
		}},
		{"存在しない", func(*o2Fixture) uuid.UUID { return uuid.New() }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newO2Fixture(t)
			id := tt.drop(f)
			before := dropExpiresAt(t, f.tx, id)

			testutil.ExpectProblem(t, f.send(id, campusCenter), problem.NotFound)
			f.expectUnchanged(id, before, nil)
		})
	}
}

// タンクは、最後に送ってから 1 時間たつと満タンになる（ちょうど 1 時間なら送れる）。満タンでなければ 409 tank_not_full。
func TestSendO2_Tank(t *testing.T) {
	tests := []struct {
		name string
		ago  time.Duration
		want int
	}{
		{"ちょうど1時間前に送った", profile.TankRefill, http.StatusOK},
		{"1時間たっていない", profile.TankRefill - time.Second, http.StatusConflict},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newO2Fixture(t)
			id := f.caughtDrop(testutil.DropSpec{})
			f.useTank(tt.ago)
			before := dropExpiresAt(t, f.tx, id)
			beforeTank := f.tankUsedAt()

			rec := f.send(id, campusCenter)

			if tt.want == http.StatusOK {
				testutil.ExpectStatus(t, rec, http.StatusOK)
				return
			}
			testutil.ExpectProblem(t, rec, problem.TankNotFull)
			f.expectUnchanged(id, before, beforeTank)
		})
	}
}

// タンクが空なら、拾っていない Drop にも 409 を返す（404 より先に判定し、Drop の存在を明かさない）。
func TestSendO2_TankBeforeDrop(t *testing.T) {
	f := newO2Fixture(t)
	f.useTank(time.Minute)

	testutil.ExpectProblem(t, f.send(uuid.New(), campusCenter), problem.TankNotFull)
}

// 残り寿命は 7 日まで。超える分は切り捨て、延びた秒数だけを記録する。すでに 7 日以上残っていれば、延ばさず縮めもしない。
func TestSendO2_SevenDayCap(t *testing.T) {
	const sevenDays = 7 * 24 * time.Hour
	t.Run("超える分を切り捨てる", func(t *testing.T) {
		f := newO2Fixture(t)
		id := f.caughtDrop(testutil.DropSpec{ExpiresIn: sevenDays - time.Hour})
		before := dropExpiresAt(t, f.tx, id)

		testutil.ExpectStatus(t, f.send(id, campusCenter), http.StatusOK)
		if got, want := dropExpiresAt(t, f.tx, id), f.now.Add(sevenDays); !got.Equal(want) {
			t.Errorf("expires_at = %v, want %v", got, want)
		}
		want := int(f.now.Add(sevenDays).Sub(before).Round(time.Second).Seconds())
		if got := addedSeconds(t, f.tx, id); got != want {
			t.Errorf("added_seconds = %d, want %d", got, want)
		}
	})
	for _, left := range []time.Duration{sevenDays, sevenDays + 24*time.Hour} {
		t.Run("残り "+left.String(), func(t *testing.T) {
			f := newO2Fixture(t)
			id := f.caughtDrop(testutil.DropSpec{ExpiresIn: left})
			before := dropExpiresAt(t, f.tx, id)

			testutil.ExpectStatus(t, f.send(id, campusCenter), http.StatusOK)
			if got := dropExpiresAt(t, f.tx, id); !got.Equal(before) {
				t.Errorf("expires_at = %v, want %v（7 日以上残っているので変えない）", got, before)
			}
			if got := addedSeconds(t, f.tx, id); got != 0 {
				t.Errorf("added_seconds = %d, want 0", got)
			}
		})
	}
}

// 距離は、正確な位置との距離が 25m ＋ 誤差 以内かで判定する。遠ければ 422 out_of_range で、何も変えない。
func TestSendO2_OutOfRange(t *testing.T) {
	f := newO2Fixture(t)
	id := f.caughtDrop(testutil.DropSpec{})
	before := dropExpiresAt(t, f.tx, id)

	// 40m 離れていて、25m ＋ 誤差 5m より遠い
	testutil.ExpectProblem(t, f.send(id, north(campusCenter, 40, 5)), problem.OutOfRange)
	f.expectUnchanged(id, before, nil)
}

// 位置の確認で断ったら、そのエラーをそのまま返し、何も変えない。
func TestSendO2_PositionRejected(t *testing.T) {
	f := newO2Fixture(t)
	id := f.caughtDrop(testutil.DropSpec{})
	before := dropExpiresAt(t, f.tx, id)

	testutil.ExpectProblem(t, f.send(id, north(campusCenter, 0, testLocation.MaxAccuracyM+1)), problem.LowAccuracy)
	f.expectUnchanged(id, before, nil)
}

// 満タンのタンクで同時に2回送ると、タンクの行ロックで1回だけ通り、もう1回は 409 tank_not_full になる。
// 寿命は1回分だけ延び、O2 の記録も1件だけ。
// 2つのトランザクションが要るので、データをコミットし、テストの終わりに消す（testutil.Pool・CleanupUsers）。
func TestSendO2_Concurrent(t *testing.T) {
	pool := testutil.Pool(t)
	ctx := context.Background()

	setup, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	defer func() { _ = setup.Rollback(ctx) }()
	testutil.RequireCampus(t, setup)
	sender := testutil.CreateUser(t, setup)
	author := testutil.CreateUser(t, setup)
	testutil.CleanupUsers(t, sender, author)
	id := testutil.CreateDrop(t, setup, testutil.DropSpec{Author: author, ExpiresIn: 2 * time.Hour})
	insertCatch(t, setup, sender.Bytes, id)
	if err := setup.Commit(ctx); err != nil {
		t.Fatalf("commit: %v", err)
	}
	before := dropExpiresAt(t, pool, id)

	api := newTestAPI(t, pool, &fakeSigner{})
	body := testutil.JSON(t, map[string]any{"position": campusCenter})
	start := make(chan struct{})
	statuses := make([]int, 2)
	var wg sync.WaitGroup
	for i := range statuses {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			rec := testutil.Send(t, api, testutil.Request{
				Method: http.MethodPost,
				Path:   "/v1/drops/" + id.String() + "/o2",
				Body:   body,
				UserID: sender.Bytes,
			})
			statuses[i] = rec.Code
		}()
	}
	close(start)
	wg.Wait()

	ok, conflict := 0, 0
	for _, s := range statuses {
		switch s {
		case http.StatusOK:
			ok++
		case http.StatusConflict:
			conflict++
		}
	}
	if ok != 1 || conflict != 1 {
		t.Fatalf("statuses = %v, want 200 と 409 が1つずつ", statuses)
	}
	if got, want := dropExpiresAt(t, pool, id), before.Add(3*time.Hour); !got.Equal(want) {
		t.Errorf("expires_at = %v, want %v（1回分だけ延びる）", got, want)
	}
	if n := o2Events(t, pool, id); n != 1 {
		t.Errorf("o2_events = %d, want 1", n)
	}
}

// parseTime は、レスポンスの時刻（RFC 3339 の文字列）を読む。
func parseTime(t *testing.T, v any) time.Time {
	t.Helper()
	s, ok := v.(string)
	if !ok {
		t.Fatalf("時刻が文字列ではありません: %v", v)
	}
	at, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		t.Fatalf("時刻を読めません: %v", err)
	}
	return at
}
