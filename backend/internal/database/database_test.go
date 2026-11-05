package database

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestNewConfig_DisablesStatementCache(t *testing.T) {
	cfg, err := newConfig("postgresql://user:pass@localhost:6543/postgres")
	if err != nil {
		t.Fatalf("newConfig() error = %v", err)
	}
	if cfg.ConnConfig.DefaultQueryExecMode != pgx.QueryExecModeExec {
		t.Errorf("DefaultQueryExecMode = %v, want %v", cfg.ConnConfig.DefaultQueryExecMode, pgx.QueryExecModeExec)
	}
	if cfg.ConnConfig.StatementCacheCapacity != 0 {
		t.Errorf("StatementCacheCapacity = %d, want 0", cfg.ConnConfig.StatementCacheCapacity)
	}
	if cfg.ConnConfig.DescriptionCacheCapacity != 0 {
		t.Errorf("DescriptionCacheCapacity = %d, want 0", cfg.ConnConfig.DescriptionCacheCapacity)
	}
}

func TestNewConfig_InvalidURLDoesNotEchoSecret(t *testing.T) {
	// 不正な形式の URL（ホストの括弧が閉じていない）。パスワードの部分をエラーに含めないことを確かめる。
	_, err := newConfig("postgresql://user:s3cret@[::1/postgres")
	if err == nil {
		t.Fatal("newConfig() error = nil, want error")
	}
	if strings.Contains(err.Error(), "s3cret") {
		t.Errorf("error %q contains the database password", err)
	}
}

func TestNew_UnreachableReturnsError(t *testing.T) {
	// 接続先のポートは閉じているはず。Ping が失敗し、プールは閉じられてエラーになる。
	_, err := New(context.Background(), "postgresql://user:s3cret@127.0.0.1:1/postgres?sslmode=disable")
	if err == nil {
		t.Fatal("New() error = nil, want error")
	}
	if strings.Contains(err.Error(), "s3cret") {
		t.Errorf("error %q contains the database password", err)
	}
}
