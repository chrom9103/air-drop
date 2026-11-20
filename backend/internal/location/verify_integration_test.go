package location_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chrom9103/air-drop/backend/internal/location"
	"github.com/chrom9103/air-drop/backend/internal/problem"
	"github.com/chrom9103/air-drop/backend/internal/testutil"
)

// テストで使う位置。実在の利用者の位置ではない。
// キャンパスの中の点は、supabase/data/campus-boundary.geojson の境界から 100m 以上内側にある。
var (
	// campusCenter は、キャンパスの中央付近。
	campusCenter = location.Position{Lat: 35.5667, Lng: 139.4025, AccuracyM: 10}
	// campusNearCenter は、campusCenter から北へ約33m。
	campusNearCenter = location.Position{Lat: 35.5670, Lng: 139.4025, AccuracyM: 10}
	// campusNorth は、campusCenter から北へ約130m。
	campusNorth = location.Position{Lat: 35.5679, Lng: 139.4025, AccuracyM: 5}
	// outsideCampus は、キャンパスの境界の南側の外。
	outsideCampus = location.Position{Lat: 35.5600, Lng: 139.4000, AccuracyM: 10}
)

// testConfig は、docs の仮の値と同じしきい値。
var testConfig = location.Config{MaxAccuracyM: 50, MaxSpeedMPS: 10}

// requireCampus は、開発用 Supabase に campus の行があることを確かめる。ないとキャンパスの判定のテストが意味をなさない。
func requireCampus(t *testing.T, tx pgx.Tx) {
	t.Helper()
	var n int
	if err := tx.QueryRow(context.Background(), `select count(*) from public.campus`).Scan(&n); err != nil {
		t.Fatalf("count campus: %v", err)
	}
	if n == 0 {
		t.Fatal("開発用 Supabase に campus の行がありません（supabase/data/campus-boundary.geojson を投入してください）")
	}
}

// lastPosition は、user_last_positions の行の緯度・経度・誤差・時刻を返す。行がなければ ok が false。
func lastPosition(t *testing.T, tx pgx.Tx, userID pgtype.UUID) (pos location.Position, recordedAt time.Time, ok bool) {
	t.Helper()
	err := tx.QueryRow(context.Background(), `
		select extensions.st_y(location::extensions.geometry), extensions.st_x(location::extensions.geometry), accuracy_m, recorded_at
		from public.user_last_positions where user_id = $1`, userID).
		Scan(&pos.Lat, &pos.Lng, &pos.AccuracyM, &recordedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return location.Position{}, time.Time{}, false
	}
	if err != nil {
		t.Fatalf("select user_last_positions: %v", err)
	}
	return pos, recordedAt, true
}

func TestVerify_OutOfCampus(t *testing.T) {
	tx := testutil.NewTx(t)
	requireCampus(t, tx)
	userID := testutil.CreateUser(t, tx)

	err := location.NewChecker(testConfig).Verify(context.Background(), tx, userID, outsideCampus, time.Now())

	location.AssertCode(t, err, problem.OutOfCampus)
	if _, _, ok := lastPosition(t, tx, userID); ok {
		t.Error("user_last_positions に行ができた（断ったときは記録しない）")
	}
}

func TestVerify_FirstPositionIsRecorded(t *testing.T) {
	tx := testutil.NewTx(t)
	requireCampus(t, tx)
	userID := testutil.CreateUser(t, tx)
	now := time.Date(2026, 11, 18, 3, 0, 0, 0, time.UTC)

	if err := location.NewChecker(testConfig).Verify(context.Background(), tx, userID, campusCenter, now); err != nil {
		t.Fatalf("Verify() error = %v", err)
	}

	got, recordedAt, ok := lastPosition(t, tx, userID)
	if !ok {
		t.Fatal("user_last_positions に行がない")
	}
	assertSamePosition(t, got, campusCenter)
	if !recordedAt.Equal(now) {
		t.Errorf("recorded_at = %v, want %v", recordedAt, now)
	}
}

func TestVerify_WalkingUpdatesPosition(t *testing.T) {
	tx := testutil.NewTx(t)
	requireCampus(t, tx)
	userID := testutil.CreateUser(t, tx)
	c := location.NewChecker(testConfig)
	start := time.Date(2026, 11, 18, 3, 0, 0, 0, time.UTC)

	if err := c.Verify(context.Background(), tx, userID, campusCenter, start); err != nil {
		t.Fatalf("Verify(1回目) error = %v", err)
	}
	// 1分で約33m（誤差を引くと約13m）。歩く速さなので通る。
	later := start.Add(time.Minute)
	if err := c.Verify(context.Background(), tx, userID, campusNearCenter, later); err != nil {
		t.Fatalf("Verify(2回目) error = %v", err)
	}

	got, recordedAt, _ := lastPosition(t, tx, userID)
	assertSamePosition(t, got, campusNearCenter)
	if !recordedAt.Equal(later) {
		t.Errorf("recorded_at = %v, want %v", recordedAt, later)
	}
}

func TestVerify_TooFastIsRejectedAndKeepsLastPosition(t *testing.T) {
	tx := testutil.NewTx(t)
	requireCampus(t, tx)
	userID := testutil.CreateUser(t, tx)
	c := location.NewChecker(testConfig)
	start := time.Date(2026, 11, 18, 3, 0, 0, 0, time.UTC)

	if err := c.Verify(context.Background(), tx, userID, campusCenter, start); err != nil {
		t.Fatalf("Verify(1回目) error = %v", err)
	}
	// 1秒で約130m（誤差を引いても約115m）。秒速10mを超えるので断る。
	err := c.Verify(context.Background(), tx, userID, campusNorth, start.Add(time.Second))

	location.AssertCode(t, err, problem.PositionRejected)
	got, recordedAt, _ := lastPosition(t, tx, userID)
	assertSamePosition(t, got, campusCenter)
	if !recordedAt.Equal(start) {
		t.Errorf("recorded_at = %v, want %v（断ったときは更新しない）", recordedAt, start)
	}
}

func TestVerify_SameMoveIsAcceptedAfterEnoughTime(t *testing.T) {
	tx := testutil.NewTx(t)
	requireCampus(t, tx)
	userID := testutil.CreateUser(t, tx)
	c := location.NewChecker(testConfig)
	start := time.Date(2026, 11, 18, 3, 0, 0, 0, time.UTC)

	if err := c.Verify(context.Background(), tx, userID, campusCenter, start); err != nil {
		t.Fatalf("Verify(1回目) error = %v", err)
	}
	// 同じ約130mでも、1分かければ秒速2m程度なので通る。
	if err := c.Verify(context.Background(), tx, userID, campusNorth, start.Add(time.Minute)); err != nil {
		t.Fatalf("Verify(2回目) error = %v", err)
	}
}

// assertSamePosition は、DB を往復した位置が送った位置と同じかを確かめる（誤差は real なので少しの差を許す）。
func assertSamePosition(t *testing.T, got, want location.Position) {
	t.Helper()
	const eps = 1e-6
	if diff(got.Lat, want.Lat) > eps || diff(got.Lng, want.Lng) > eps || diff(got.AccuracyM, want.AccuracyM) > 1e-3 {
		t.Errorf("position = %+v, want %+v", got, want)
	}
}

func diff(a, b float64) float64 {
	if a > b {
		return a - b
	}
	return b - a
}

// TestVerify_WithoutProfileFails は、ロックする profiles の行がなければ、位置を記録せずにエラーを返すことを確かめる。
// 同時のリクエストを順番に処理するため、初めての位置でも profiles の行をロックしてから比べる。
func TestVerify_WithoutProfileFails(t *testing.T) {
	tx := testutil.NewTx(t)
	requireCampus(t, tx)
	userID := testutil.CreateAuthUser(t, tx) // auth.users にだけいて、profiles の行はない

	err := location.NewChecker(testConfig).Verify(context.Background(), tx, userID, campusCenter, time.Now())

	if !errors.Is(err, pgx.ErrNoRows) {
		t.Fatalf("Verify() error = %v, want pgx.ErrNoRows", err)
	}
	if _, _, ok := lastPosition(t, tx, userID); ok {
		t.Error("user_last_positions に行ができた")
	}
}
