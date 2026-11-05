// Package database は、Supabase Postgres への接続プールを作る。
package database

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// pingTimeout は、起動時の疎通確認を待つ時間。
const pingTimeout = 5 * time.Second

// New は接続プールを作り、Postgres に接続できることを確かめる。
// 接続できなければプールを閉じてエラーを返す。エラーには接続文字列を含めない（パスワードを含むため）。
func New(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	cfg, err := newConfig(databaseURL)
	if err != nil {
		return nil, err
	}

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("database: create pool: %w", err)
	}

	pingCtx, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("database: ping: %w", err)
	}
	return pool, nil
}

// newConfig は接続プールの設定を作る。接続はしない。
func newConfig(databaseURL string) (*pgxpool.Config, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		// pgx のエラーには入力の接続文字列が含まれるため、中身を返さない。
		return nil, errors.New("database: DATABASE_URL の形式が正しくありません")
	}

	// Supavisor のトランザクションモードでは、名前付きのプリペアドステートメントを
	// 接続をまたいで使えないため、ステートメントのキャッシュを使わない。
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeExec
	cfg.ConnConfig.StatementCacheCapacity = 0
	cfg.ConnConfig.DescriptionCacheCapacity = 0

	return cfg, nil
}
