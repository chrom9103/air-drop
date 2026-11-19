// profile_test.go は、DBProfileEnsurer を開発用 Supabase に対して確かめる統合テスト。
// testutil を使うので、import の循環を避けるため外側のパッケージ（auth_test）にする。
package auth_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/chrom9103/air-drop/backend/internal/auth"
	"github.com/chrom9103/air-drop/backend/internal/testutil"
)

// TestDBProfileEnsurer_CreatesProfile は、profiles の行がない利用者に行を作り、作った行を返すこと、
// 2回目以降に呼んでも同じ行を返すことを確かめる。
func TestDBProfileEnsurer_CreatesProfile(t *testing.T) {
	tx := testutil.NewTx(t)
	id := testutil.CreateAuthUser(t, tx) // auth.users にだけいる（ログインしたばかり）
	ensurer := auth.NewProfileEnsurer(tx)
	ctx := context.Background()

	for i := range 2 {
		p, err := ensurer.EnsureProfile(ctx, uuid.UUID(id.Bytes))
		if err != nil {
			t.Fatalf("EnsureProfile (call %d) error = %v", i+1, err)
		}
		// 作成直後は一般の利用者で、未同意・ニックネーム未設定・満タン
		want := auth.Profile{ID: uuid.UUID(id.Bytes), Role: auth.RoleUser}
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

// TestDBProfileEnsurer_KeepsExistingProfile は、すでにある行を書き換えず、その行の値を返すことを確かめる。
func TestDBProfileEnsurer_KeepsExistingProfile(t *testing.T) {
	tx := testutil.NewTx(t)
	id := testutil.CreateUser(t, tx) // profiles の行もある
	ctx := context.Background()
	if _, err := tx.Exec(ctx, `update public.profiles
		set nickname = 'テスト', role = 'admin', guidelines_agreed_at = now(), o2_last_used_at = now()
		where id = $1`, id); err != nil {
		t.Fatal(err)
	}

	p, err := auth.NewProfileEnsurer(tx).EnsureProfile(ctx, uuid.UUID(id.Bytes))
	if err != nil {
		t.Fatalf("EnsureProfile error = %v", err)
	}
	if p.Nickname == nil || *p.Nickname != "テスト" {
		t.Error("returned nickname is not the stored value")
	}
	if p.Role != auth.RoleAdmin || !p.Agreed() || p.O2LastUsedAt == nil || p.SuspendedAt != nil {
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

// TestDBProfileEnsurer_UnknownUser は、auth.users にいない利用者（削除した直後など）なら
// ErrUnknownUser を返すことを確かめる。
func TestDBProfileEnsurer_UnknownUser(t *testing.T) {
	tx := testutil.NewTx(t)

	_, err := auth.NewProfileEnsurer(tx).EnsureProfile(context.Background(), uuid.New())

	if !errors.Is(err, auth.ErrUnknownUser) {
		t.Errorf("EnsureProfile error = %v, want ErrUnknownUser", err)
	}
}
