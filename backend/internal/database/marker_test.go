// marker_test.go は、drops の変更を光の粒（drop_markers）に写すトリガー（sync_drop_marker、docs/db.md §4.4）を確かめる。
// 開発用 Supabase に対する統合テスト。テストごとのトランザクションの中で動かし、最後にロールバックする。
// DATABASE_URL がなければ、手元では飛ばす（testutil.NewTx）。
package database_test

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chrom9103/air-drop/backend/internal/testutil"
)

// marker は、drop_markers の1行。
type marker struct {
	lat, lng  float64
	expiresAt time.Time
}

// readMarkers は、Drop の光の粒を返す（なければ空）。
func readMarkers(t *testing.T, tx pgx.Tx, id uuid.UUID) []marker {
	t.Helper()
	rows, err := tx.Query(context.Background(),
		`select lat, lng, expires_at from public.drop_markers where drop_id = $1`, id)
	if err != nil {
		t.Fatalf("select drop_markers: %v", err)
	}
	defer rows.Close()
	var ms []marker
	for rows.Next() {
		var m marker
		if err := rows.Scan(&m.lat, &m.lng, &m.expiresAt); err != nil {
			t.Fatalf("scan drop_markers: %v", err)
		}
		ms = append(ms, m)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("select drop_markers: %v", err)
	}
	return ms
}

func execOrFatal(t *testing.T, tx pgx.Tx, sql string, args ...any) {
	t.Helper()
	if _, err := tx.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
}

func dropExpiresAt(t *testing.T, tx pgx.Tx, id uuid.UUID) time.Time {
	t.Helper()
	var at time.Time
	if err := tx.QueryRow(context.Background(), `select expires_at from public.drops where id = $1`, id).Scan(&at); err != nil {
		t.Fatalf("select drops.expires_at: %v", err)
	}
	return at
}

// 表示中の Drop を作ると光の粒ができ、非表示にすると消え、表示に戻すと作り直される（DB-13）。
// 作り直した粒は、ぼかした位置（display_location）と今の寿命を持つ。
func TestSyncDropMarker_HideAndRestore(t *testing.T) {
	tx := testutil.NewTx(t)
	author := testutil.CreateUser(t, tx)
	const displayLat, displayLng = testutil.CampusCenterLat + 0.0001, testutil.CampusCenterLng + 0.0002
	id := testutil.CreateDrop(t, tx, testutil.DropSpec{Author: author, DisplayLat: displayLat, DisplayLng: displayLng})

	if n := len(readMarkers(t, tx, id)); n != 1 {
		t.Fatalf("作ったときの光の粒 = %d, want 1", n)
	}

	execOrFatal(t, tx, `update public.drops set status = 'hidden', hidden_at = now() where id = $1`, id)
	if n := len(readMarkers(t, tx, id)); n != 0 {
		t.Fatalf("非表示にしたときの光の粒 = %d, want 0", n)
	}

	execOrFatal(t, tx, `update public.drops set status = 'active', hidden_at = null where id = $1`, id)
	ms := readMarkers(t, tx, id)
	if len(ms) != 1 {
		t.Fatalf("表示に戻したときの光の粒 = %d, want 1", len(ms))
	}
	const eps = 1e-9
	if math.Abs(ms[0].lat-displayLat) > eps || math.Abs(ms[0].lng-displayLng) > eps {
		t.Errorf("光の粒の位置 = (%v, %v), want ぼかした位置 (%v, %v)", ms[0].lat, ms[0].lng, displayLat, displayLng)
	}
	if want := dropExpiresAt(t, tx, id); !ms[0].expiresAt.Equal(want) {
		t.Errorf("光の粒の寿命 = %v, want %v（drops.expires_at）", ms[0].expiresAt, want)
	}
}

// 非表示で作った Drop を表示にしても、光の粒ができる（作ったときには粒がない）。
func TestSyncDropMarker_RestoreCreatedHidden(t *testing.T) {
	tx := testutil.NewTx(t)
	id := testutil.CreateDrop(t, tx, testutil.DropSpec{Author: testutil.CreateUser(t, tx), Hidden: true})
	if n := len(readMarkers(t, tx, id)); n != 0 {
		t.Fatalf("非表示で作ったときの光の粒 = %d, want 0", n)
	}

	execOrFatal(t, tx, `update public.drops set status = 'active', hidden_at = null where id = $1`, id)
	if n := len(readMarkers(t, tx, id)); n != 1 {
		t.Errorf("表示にしたときの光の粒 = %d, want 1", n)
	}
}

// 表示中のまま他の列や寿命を変えても、光の粒は増えない。寿命の変更（O2）は粒にも写る（DB-05 からの挙動）。
func TestSyncDropMarker_UpdateWhileActive(t *testing.T) {
	tx := testutil.NewTx(t)
	id := testutil.CreateDrop(t, tx, testutil.DropSpec{Author: testutil.CreateUser(t, tx)})

	execOrFatal(t, tx, `update public.drops set body_text = 'テストの本文二' where id = $1`, id)
	if n := len(readMarkers(t, tx, id)); n != 1 {
		t.Fatalf("本文を変えたときの光の粒 = %d, want 1", n)
	}

	execOrFatal(t, tx, `update public.drops set expires_at = expires_at + interval '1 hour' where id = $1`, id)
	ms := readMarkers(t, tx, id)
	if len(ms) != 1 {
		t.Fatalf("寿命を延ばしたときの光の粒 = %d, want 1", len(ms))
	}
	if want := dropExpiresAt(t, tx, id); !ms[0].expiresAt.Equal(want) {
		t.Errorf("光の粒の寿命 = %v, want %v（延ばした drops.expires_at）", ms[0].expiresAt, want)
	}
}

// 非表示のまま他の列を変えても、光の粒はできない。
func TestSyncDropMarker_UpdateWhileHidden(t *testing.T) {
	tx := testutil.NewTx(t)
	id := testutil.CreateDrop(t, tx, testutil.DropSpec{Author: testutil.CreateUser(t, tx), Hidden: true})

	execOrFatal(t, tx, `update public.drops set expires_at = expires_at + interval '1 hour' where id = $1`, id)
	if n := len(readMarkers(t, tx, id)); n != 0 {
		t.Errorf("非表示のまま寿命を変えたときの光の粒 = %d, want 0", n)
	}
}
