// store_test.go は、Store を開発用 Supabase に対して確かめる統合テスト
// （偽の DB を使うものは、名前の後ろに FakeDB と書く。DATABASE_URL がなくても動く）。
// testutil を使うので、import の循環を避けるため外側のパッケージ（profile_test）にする。
package profile_test

import (
	"context"
	"errors"
	"strings"
	"testing"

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
		// 作成直後は一般の利用者で、未同意・ニックネーム未設定・満タン
		want := profile.Profile{ID: uuid.UUID(id.Bytes), Role: profile.RoleUser}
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
	if p.Role != profile.RoleAdmin || !p.Agreed() || p.O2LastUsedAt == nil || p.SuspendedAt != nil {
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

// TestStore_UnknownUser は、auth.users にいない利用者（削除した直後など）なら
// ErrNotFound を返すことを確かめる。
func TestStore_UnknownUser(t *testing.T) {
	tx := testutil.NewTx(t)

	_, err := profile.NewStore(tx).EnsureProfile(context.Background(), uuid.New())

	if !errors.Is(err, profile.ErrNotFound) {
		t.Errorf("EnsureProfile error = %v, want ErrNotFound", err)
	}
}

// noRowsDB は、どの問い合わせも行を返さない DB。EnsureProfile（on conflict do nothing で行を返さない）と
// 読み直し（GetProfile）の間に、行が消えた場合などを作る。期限のない context で呼ばれた回数（noDeadline）も数える。
type noRowsDB struct{ queries, noDeadline int }

func (d *noRowsDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, errors.New("unexpected Exec")
}

func (d *noRowsDB) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("unexpected Query")
}

func (d *noRowsDB) QueryRow(ctx context.Context, _ string, _ ...any) pgx.Row {
	d.queries++
	if _, ok := ctx.Deadline(); !ok {
		d.noDeadline++
	}
	return noRow{}
}

type noRow struct{}

func (noRow) Scan(...any) error { return pgx.ErrNoRows }

// TestStore_GoneBeforeReread_FakeDB は、同時の初回リクエストで相手が先に行を作り、読み直す前に
// その行が消えた（利用者の削除のカスケード）ときに、500 ではなく ErrNotFound（401）にすることを確かめる。
// DB を使わない。
func TestStore_GoneBeforeReread_FakeDB(t *testing.T) {
	db := &noRowsDB{}

	_, err := profile.NewStore(db).EnsureProfile(context.Background(), uuid.New())

	if !errors.Is(err, profile.ErrNotFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
	if db.queries != 3 {
		t.Errorf("queries = %d, want 3 (read, ensure and reread)", db.queries)
	}
}

// existingRowDB は、どの問い合わせにも1行を返す DB。行がすでにある利用者を作る。実行した SQL を覚える。
type existingRowDB struct{ sqls []string }

func (d *existingRowDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, errors.New("unexpected Exec")
}

func (d *existingRowDB) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("unexpected Query")
}

func (d *existingRowDB) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	d.sqls = append(d.sqls, sql)
	return existingRow{}
}

type existingRow struct{}

func (existingRow) Scan(...any) error { return nil }

// TestStore_ExistingProfileIsReadOnly_FakeDB は、行がすでにある利用者では、読むだけの問い合わせ1つで済ませ、
// 行を作る問い合わせ（insert）を使わないことを確かめる。認証のたびに呼ばれるため。
func TestStore_ExistingProfileIsReadOnly_FakeDB(t *testing.T) {
	db := &existingRowDB{}

	if _, err := profile.NewStore(db).EnsureProfile(context.Background(), uuid.New()); err != nil {
		t.Fatalf("EnsureProfile error = %v", err)
	}

	if len(db.sqls) != 1 {
		t.Fatalf("queries = %d, want 1", len(db.sqls))
	}
	if strings.Contains(strings.ToLower(db.sqls[0]), "insert") {
		t.Error("EnsureProfile used an insert for an existing profile")
	}
}

// storeCalls は、Store のどのメソッドも同じように確かめるための呼び出し。
var storeCalls = []struct {
	name string
	call func(s *profile.Store, id uuid.UUID) error
}{
	{"EnsureProfile", func(s *profile.Store, id uuid.UUID) error {
		_, err := s.EnsureProfile(context.Background(), id)
		return err
	}},
	{"AgreeGuidelines", func(s *profile.Store, id uuid.UUID) error {
		_, err := s.AgreeGuidelines(context.Background(), id)
		return err
	}},
	{"UpdateNickname", func(s *profile.Store, id uuid.UUID) error {
		_, err := s.UpdateNickname(context.Background(), id, "あおぞら")
		return err
	}},
}

// TestStore_NotFound_FakeDB は、行がない（利用者が消えた）ときに、どのメソッドも ErrNotFound を返すことを確かめる。
// HTTP の応答（401）への変換は auth.ProfileError が行う。
func TestStore_NotFound_FakeDB(t *testing.T) {
	for _, c := range storeCalls {
		t.Run(c.name, func(t *testing.T) {
			if err := c.call(profile.NewStore(&noRowsDB{}), uuid.New()); !errors.Is(err, profile.ErrNotFound) {
				t.Errorf("err = %v, want ErrNotFound", err)
			}
		})
	}
}

// TestStore_HasDeadline_FakeDB は、どのメソッドも期限を付けて DB を呼ぶことを確かめる。
// DB や pooler が応答しないときに、リクエストと接続が止まったままにならないように。
func TestStore_HasDeadline_FakeDB(t *testing.T) {
	for _, c := range storeCalls {
		t.Run(c.name, func(t *testing.T) {
			db := &noRowsDB{}
			_ = c.call(profile.NewStore(db), uuid.New())
			if db.queries == 0 {
				t.Fatal("DB was not called")
			}
			if db.noDeadline != 0 {
				t.Errorf("DB calls without a deadline = %d, want 0", db.noDeadline)
			}
		})
	}
}
