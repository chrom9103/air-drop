package database

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// InTx は、fn を1つのトランザクションで実行する。fn が nil を返せばコミットし、エラーを返せばロールバックする。
//
//   - timeout は、トランザクション全体（Begin からコミットまで）の期限。行のロックを持ったまま待ち続けないようにする。
//     fn に渡す ctx にもこの期限が付いているので、fn の中の DB の呼び出しには、その ctx を渡す。
//   - fn が返したエラーは、そのまま返す（problem のエラーなら、ハンドラーはそのままレスポンスにできる）。
//     Begin・Commit の失敗は、包んで返す。ハンドラーは problem.OrInternal で 500 にする。
//   - ロールバックすると、fn の中で書いたものはすべて取り消される（位置の確認で記録した位置も含む。docs/db.md §4.1）。
//   - db が pgx.Tx（統合テスト）なら、Begin はセーブポイントを作るので、テストのトランザクションの中で入れ子になって動く。
func InTx(ctx context.Context, db DB, timeout time.Duration, fn func(ctx context.Context, tx pgx.Tx) error) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	tx, err := db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("database: begin: %w", err)
	}
	// コミットした後の Rollback は何もしない。fn が失敗したときは、ここで取り消す。
	defer func() { _ = tx.Rollback(ctx) }()

	if err := fn(ctx, tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("database: commit: %w", err)
	}
	return nil
}

// UUID は、uuid.UUID を sqlc の引数の型（pgtype.UUID）にする。
func UUID(id uuid.UUID) pgtype.UUID {
	return pgtype.UUID{Bytes: id, Valid: true}
}
