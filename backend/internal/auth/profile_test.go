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

// TestDBProfileEnsurer_CreatesProfile は、profiles の行がない利用者に行を作ること、
// 2回目以降に呼んでもエラーにならないことを確かめる。
func TestDBProfileEnsurer_CreatesProfile(t *testing.T) {
	tx := testutil.NewTx(t)
	id := testutil.CreateAuthUser(t, tx) // auth.users にだけいる（ログインしたばかり）
	ensurer := auth.NewProfileEnsurer(tx)
	ctx := context.Background()

	for i := range 2 {
		if err := ensurer.EnsureProfile(ctx, uuid.UUID(id.Bytes)); err != nil {
			t.Fatalf("EnsureProfile (call %d) error = %v", i+1, err)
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

// TestDBProfileEnsurer_KeepsExistingProfile は、すでにある行を書き換えないことを確かめる。
func TestDBProfileEnsurer_KeepsExistingProfile(t *testing.T) {
	tx := testutil.NewTx(t)
	id := testutil.CreateUser(t, tx) // profiles の行もある
	ctx := context.Background()
	if _, err := tx.Exec(ctx, `update public.profiles set nickname = 'テスト' where id = $1`, id); err != nil {
		t.Fatal(err)
	}

	if err := auth.NewProfileEnsurer(tx).EnsureProfile(ctx, uuid.UUID(id.Bytes)); err != nil {
		t.Fatalf("EnsureProfile error = %v", err)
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

	err := auth.NewProfileEnsurer(tx).EnsureProfile(context.Background(), uuid.New())

	if !errors.Is(err, auth.ErrUnknownUser) {
		t.Errorf("EnsureProfile error = %v, want ErrUnknownUser", err)
	}
}
