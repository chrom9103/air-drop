package drop

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chrom9103/air-drop/backend/internal/location"
	"github.com/chrom9103/air-drop/backend/internal/storage"
	"github.com/chrom9103/air-drop/backend/internal/testutil"
)

// このパッケージのテストで共通に使う道具。Drop を作るのは testutil.CreateDrop（internal/admin のテストでも使う）。

// campusCenter は、キャンパスの中央付近の現在地（誤差 10m）。実在の利用者の位置ではない。
var campusCenter = location.Position{Lat: testutil.CampusCenterLat, Lng: testutil.CampusCenterLng, AccuracyM: 10}

// north は、p から北へ m メートルずらし、誤差を accuracyM にした位置を返す。
func north(p location.Position, m, accuracyM float64) location.Position {
	return location.Position{Lat: p.Lat + m/testutil.MetersPerDegreeLat, Lng: p.Lng, AccuracyM: accuracyM}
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
// 断ったリクエストで、位置の確認の記録が取り消されたか（ロールバックしたか）を確かめるのに使う。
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

// signedURLFor は、fakeSigner がパス path に返す URL。
func signedURLFor(path string) string { return "https://storage.test/sign/" + path }

// insertCatch は、利用者 userID が Drop dropID を拾った記録を入れる。
func insertCatch(t *testing.T, tx pgx.Tx, userID, dropID uuid.UUID) {
	t.Helper()
	if _, err := tx.Exec(context.Background(), `insert into public.catches (user_id, drop_id) values ($1, $2)`, userID, dropID); err != nil {
		t.Fatalf("insert catches: %v", err)
	}
}

// insertReport は、利用者 reporterID が Drop dropID を通報した行を、対応の状態 status で入れる。
func insertReport(t *testing.T, tx pgx.Tx, reporterID, dropID uuid.UUID, status string) {
	t.Helper()
	if _, err := tx.Exec(context.Background(),
		`insert into public.reports (drop_id, reporter_id, reason, status) values ($1, $2, 'spam', $3)`,
		dropID, reporterID, status); err != nil {
		t.Fatalf("insert reports: %v", err)
	}
}
