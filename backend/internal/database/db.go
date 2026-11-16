package database

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/chrom9103/air-drop/backend/internal/database/sqlcgen"
)

// DB は、ハンドラーが受け取る DB の口。本番では *pgxpool.Pool、統合テストでは pgx.Tx を渡す。
// テストではトランザクションを最後にロールバックするので、テストのデータはコミットされない。
// pgx.Tx の Begin はセーブポイントを作るので、ハンドラーが自分でトランザクションを張っても、
// テストのトランザクションの中で入れ子になって動く。
type DB interface {
	sqlcgen.DBTX
	Begin(ctx context.Context) (pgx.Tx, error)
}

var (
	_ DB = (*pgxpool.Pool)(nil)
	_ DB = (pgx.Tx)(nil)
)
