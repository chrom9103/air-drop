// store_test.go は、Store を開発用 Supabase に対して確かめる統合テスト
// （偽の DB を使うものは、名前の後ろに FakeDB と書く。DATABASE_URL がなくても動く）。
// testutil を使うので、import の循環を避けるため外側のパッケージ（profile_test）にする。
package profile_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/chrom9103/air-drop/backend/internal/profile"
	"github.com/chrom9103/air-drop/backend/internal/testutil"
)

// TestStore_CreatesProfile は、profiles の行がない利用者に行を作り、作った行を返すこと、
// 2回目以降に呼んでも同じ行を返すことを確かめる。
func TestStore_CreatesProfile(t *testing.T) {
	tx := testutil.NewTx(t)
	id := testutil.CreateAuthUser(t, tx) // auth.users にだけいる（ログインしたばかり）
	store := profile.NewStore(tx)
	ctx := context.Background()

	for i := range 2 {
		p, err := store.EnsureProfile(ctx, uuid.UUID(id.Bytes))
		if err != nil {
			t.Fatalf("EnsureProfile (call %d) error = %v", i+1, err)
		}
		// 作成直後は一般の利用者で、未同意・ニックネーム未設定・満タン・投稿停止でない
		want := profile.Profile{ID: uuid.UUID(id.Bytes), Role: "user"}
		if p != want {
			t.Errorf("EnsureProfile (call %d) = %+v, want %+v", i+1, p, want)
		}
	}

	var count int
	if err := tx.QueryRow(ctx, `select count(*) from public.profiles where id = $1`, id).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("profiles rows = %d, want 1", count)
	}
}

// TestStore_KeepsExistingProfile は、すでにある行を書き換えず、その行の値を返すことを確かめる。
func TestStore_KeepsExistingProfile(t *testing.T) {
	tx := testutil.NewTx(t)
	id := testutil.CreateUser(t, tx) // profiles の行もある
	ctx := context.Background()
	if _, err := tx.Exec(ctx, `update public.profiles
		set nickname = 'テスト', role = 'admin', guidelines_agreed_at = now(), o2_last_used_at = now()
		where id = $1`, id); err != nil {
		t.Fatal(err)
	}

	p, err := profile.NewStore(tx).EnsureProfile(ctx, uuid.UUID(id.Bytes))
	if err != nil {
		t.Fatalf("EnsureProfile error = %v", err)
	}
	if p.Nickname == nil || *p.Nickname != "テスト" {
		t.Error("returned nickname is not the stored value")
	}
	if p.Role != "admin" || !p.Agreed() || p.O2LastUsedAt == nil || p.SuspendedAt != nil {
		t.Errorf("EnsureProfile = role %q, agreed %v, o2_last_used_at set %v, suspended_at set %v; want the stored values",
			p.Role, p.Agreed(), p.O2LastUsedAt != nil, p.SuspendedAt != nil)
	}

	var nickname string
	if err := tx.QueryRow(ctx, `select nickname from public.profiles where id = $1`, id).Scan(&nickname); err != nil {
		t.Fatal(err)
	}
	if nickname != "テスト" {
		t.Errorf("nickname = %q, want it unchanged", nickname)
	}
}

// TestStore_UnknownUser は、auth.users にいない利用者（削除した直後など）なら ErrNotFound を返すことを確かめる。
func TestStore_UnknownUser(t *testing.T) {
	tx := testutil.NewTx(t)

	_, err := profile.NewStore(tx).EnsureProfile(context.Background(), uuid.New())

	if !errors.Is(err, profile.ErrNotFound) {
		t.Errorf("EnsureProfile error = %v, want ErrNotFound", err)
	}
}

// fakeDB は、sqlcgen.DBTX の偽物。読む問い合わせ（QueryRow）は rows を順に返し、作る問い合わせ（Exec）は execErr を返す。
// 呼ばれたときの context の期限を記録する。
type fakeDB struct {
	rows      []pgx.Row
	execErr   error
	execs     int
	deadlines []time.Time
}

func (f *fakeDB) record(ctx context.Context) {
	d, ok := ctx.Deadline()
	if !ok {
		d = time.Time{}
	}
	f.deadlines = append(f.deadlines, d)
}

func (f *fakeDB) Exec(ctx context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
	f.record(ctx)
	f.execs++
	return pgconn.CommandTag{}, f.execErr
}

func (f *fakeDB) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("fakeDB: Query is not used")
}

func (f *fakeDB) QueryRow(ctx context.Context, _ string, _ ...any) pgx.Row {
	f.record(ctx)
	if len(f.rows) == 0 {
		return errRow{errors.New("fakeDB: unexpected QueryRow")}
	}
	r := f.rows[0]
	f.rows = f.rows[1:]
	return r
}

// errRow は、Scan で err を返す pgx.Row。
type errRow struct{ err error }

func (r errRow) Scan(...any) error { return r.err }

// TestStore_ErrorsFakeDB は、DB の各段階のエラーを、どう返すかを確かめる。
func TestStore_ErrorsFakeDB(t *testing.T) {
	dbErr := errors.New("connection refused")
	noRows := errRow{pgx.ErrNoRows}
	tests := []struct {
		name      string
		db        *fakeDB
		wantErr   error
		wantExecs int
	}{
		{"読む問い合わせが失敗した", &fakeDB{rows: []pgx.Row{errRow{dbErr}}}, dbErr, 0},
		{"作る問い合わせが失敗した", &fakeDB{rows: []pgx.Row{noRows}, execErr: dbErr}, dbErr, 1},
		{"auth.users にいない", &fakeDB{rows: []pgx.Row{noRows}, execErr: &pgconn.PgError{Code: "23503"}}, profile.ErrNotFound, 1},
		{"作った後に読み直すまでに消えた", &fakeDB{rows: []pgx.Row{noRows, noRows}}, profile.ErrNotFound, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := profile.NewStore(tt.db).EnsureProfile(context.Background(), uuid.New())
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("EnsureProfile error = %v, want %v", err, tt.wantErr)
			}
			if tt.db.execs != tt.wantExecs {
				t.Errorf("Exec calls = %d, want %d", tt.db.execs, tt.wantExecs)
			}
		})
	}
}

// TestStore_HasDeadlineFakeDB は、DB のどの呼び出しにも QueryTimeout の期限が付いていることを確かめる。
func TestStore_HasDeadlineFakeDB(t *testing.T) {
	db := &fakeDB{rows: []pgx.Row{errRow{pgx.ErrNoRows}, errRow{pgx.ErrNoRows}}}
	start := time.Now()

	_, _ = profile.NewStore(db).EnsureProfile(context.Background(), uuid.New())

	if len(db.deadlines) != 3 {
		t.Fatalf("DB calls = %d, want 3 (read, create, read)", len(db.deadlines))
	}
	for i, d := range db.deadlines {
		if d.IsZero() {
			t.Errorf("call %d has no deadline", i+1)
			continue
		}
		if d.After(time.Now().Add(profile.QueryTimeout)) || d.Before(start) {
			t.Errorf("call %d deadline = %v, want within QueryTimeout from the call", i+1, d)
		}
	}
}

// TestStore_AgreeGuidelines は、同意した時刻を入れること、2回目は最初に同意した時刻のままにすることを確かめる。
func TestStore_AgreeGuidelines(t *testing.T) {
	tx := testutil.NewTx(t)
	id := uuid.UUID(testutil.CreateUser(t, tx).Bytes)
	store := profile.NewStore(tx)
	ctx := context.Background()

	first, err := store.AgreeGuidelines(ctx, id)
	if err != nil {
		t.Fatalf("AgreeGuidelines error = %v", err)
	}
	if !first.Agreed() {
		t.Fatal("AgreeGuidelines did not set guidelines_agreed_at")
	}
	// 最初の時刻を過去にずらし、2回目で書き換えないことを見る（トランザクションの中では now() が変わらないため）
	if _, err := tx.Exec(ctx, `update public.profiles set guidelines_agreed_at = '2026-01-01T00:00:00Z' where id = $1`, id); err != nil {
		t.Fatal(err)
	}
	second, err := store.AgreeGuidelines(ctx, id)
	if err != nil {
		t.Fatalf("AgreeGuidelines (second) error = %v", err)
	}
	if want := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC); second.GuidelinesAgreedAt == nil || !second.GuidelinesAgreedAt.Equal(want) {
		t.Errorf("guidelines_agreed_at = %v, want the first time %v", second.GuidelinesAgreedAt, want)
	}
}

// TestStore_UpdateNickname は、ニックネームを保存し、保存した後の行を返すことを確かめる。
func TestStore_UpdateNickname(t *testing.T) {
	tx := testutil.NewTx(t)
	id := uuid.UUID(testutil.CreateUser(t, tx).Bytes)
	ctx := context.Background()

	p, err := profile.NewStore(tx).UpdateNickname(ctx, id, "テスト")
	if err != nil {
		t.Fatalf("UpdateNickname error = %v", err)
	}
	if p.Nickname == nil || *p.Nickname != "テスト" {
		t.Error("returned nickname is not the saved value")
	}
	var nickname string
	if err := tx.QueryRow(ctx, `select nickname from public.profiles where id = $1`, id).Scan(&nickname); err != nil {
		t.Fatal(err)
	}
	if nickname != "テスト" {
		t.Errorf("stored nickname = %q, want %q", nickname, "テスト")
	}
}

// TestStore_UpdateMissingProfile は、行がない利用者の書き換えは ErrNotFound を返すことを確かめる。
func TestStore_UpdateMissingProfile(t *testing.T) {
	tx := testutil.NewTx(t)
	store := profile.NewStore(tx)
	ctx := context.Background()

	if _, err := store.AgreeGuidelines(ctx, uuid.New()); !errors.Is(err, profile.ErrNotFound) {
		t.Errorf("AgreeGuidelines error = %v, want ErrNotFound", err)
	}
	if _, err := store.UpdateNickname(ctx, uuid.New(), "テスト"); !errors.Is(err, profile.ErrNotFound) {
		t.Errorf("UpdateNickname error = %v, want ErrNotFound", err)
	}
}
