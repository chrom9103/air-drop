package database_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chrom9103/air-drop/backend/internal/database"
	"github.com/chrom9103/air-drop/backend/internal/testutil"
)

// InTx の統合テスト。testutil.NewTx のトランザクションの中で、InTx はセーブポイントを使う。
// testutil は database を import するので、外部テストのパッケージ（database_test）に置く。

// profileExists は、利用者 id の profiles の行があるかを返す。
func profileExists(t *testing.T, tx pgx.Tx, id [16]byte) bool {
	t.Helper()
	var ok bool
	if err := tx.QueryRow(context.Background(),
		`select exists (select 1 from public.profiles where id = $1)`, database.UUID(id)).Scan(&ok); err != nil {
		t.Fatalf("select profiles: %v", err)
	}
	return ok
}

// TestInTx_Commit は、fn が nil を返せば、fn の中で書いたものが残ることを確かめる。
func TestInTx_Commit(t *testing.T) {
	tx := testutil.NewTx(t)
	id := testutil.CreateAuthUser(t, tx)

	err := database.InTx(context.Background(), tx, 5*time.Second, func(ctx context.Context, inner pgx.Tx) error {
		_, err := inner.Exec(ctx, `insert into public.profiles (id) values ($1)`, id)
		return err
	})

	if err != nil {
		t.Fatalf("InTx error = %v", err)
	}
	if !profileExists(t, tx, id.Bytes) {
		t.Error("コミットしたのに、profiles の行がありません")
	}
}

// TestInTx_RollbackOnError は、fn がエラーを返せば、そのエラーをそのまま返し、fn の中で書いたものを取り消すことを確かめる。
func TestInTx_RollbackOnError(t *testing.T) {
	tx := testutil.NewTx(t)
	id := testutil.CreateAuthUser(t, tx)
	want := errors.New("rejected")

	err := database.InTx(context.Background(), tx, 5*time.Second, func(ctx context.Context, inner pgx.Tx) error {
		if _, err := inner.Exec(ctx, `insert into public.profiles (id) values ($1)`, id); err != nil {
			return err
		}
		return want
	})

	if !errors.Is(err, want) {
		t.Fatalf("InTx error = %v, want %v", err, want)
	}
	if profileExists(t, tx, id.Bytes) {
		t.Error("ロールバックしたのに、profiles の行が残っています")
	}
}

// TestUUID は、uuid.UUID を有効な pgtype.UUID にすることを確かめる。
func TestUUID(t *testing.T) {
	id := uuid.New()
	got := database.UUID(id)
	if !got.Valid || got.Bytes != id {
		t.Errorf("UUID(%s) = %+v", id, got)
	}
}
