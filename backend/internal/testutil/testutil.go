// Package testutil は、テストで共通して使う部品を持つ。
//
// 統合テストは開発用 Supabase（DATABASE_URL）に接続する。テストごとにトランザクションを張り、
// 終わったら必ずロールバックするので、テストのデータはコミットされず、Realtime にも配信されない。
// DATABASE_URL がなければ、手元では統合テストを飛ばし、CI（CI=true）では失敗させる。
package testutil

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2/humatest"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/chrom9103/air-drop/backend/internal/apiconfig"
	"github.com/chrom9103/air-drop/backend/internal/database"
)

// cleanupTimeout は、ロールバックを待つ時間。
const cleanupTimeout = 10 * time.Second

var (
	poolOnce sync.Once
	pool     *pgxpool.Pool
	poolErr  error
)

// NewAPI は、本番と同じ Huma の設定で humatest の API を作る。エンドポイントは呼び出し側で登録する。
func NewAPI(t testing.TB) humatest.TestAPI {
	t.Helper()
	_, api := humatest.New(t, apiconfig.Config())
	return api
}

// NewTx は、開発用 Supabase にトランザクションを張って返す。テストが終わるとロールバックする。
// トランザクションの中では now() が変わらないので、時刻を使う判定は Go から時刻を渡して確かめる。
func NewTx(t testing.TB) pgx.Tx {
	t.Helper()
	p := sharedPool(t)

	ctx := context.Background()
	tx, err := p.Begin(ctx)
	if err != nil {
		t.Fatalf("testutil: begin transaction: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()
		if err := tx.Rollback(ctx); err != nil {
			t.Errorf("testutil: rollback: %v", err)
		}
	})
	return tx
}

// sharedPool は、パッケージのテストで共有する接続プールを返す。
// DATABASE_URL がなければ、CI では失敗させ、手元では飛ばす。
func sharedPool(t testing.TB) *pgxpool.Pool {
	t.Helper()
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		if os.Getenv("CI") == "true" {
			t.Fatal("testutil: CI では DATABASE_URL が必要です（GitHub の Secret を確かめてください）")
		}
		t.Skip("testutil: DATABASE_URL がないので統合テストを飛ばします")
	}

	poolOnce.Do(func() {
		// database.New のエラーには接続文字列を含めない。
		pool, poolErr = database.New(context.Background(), databaseURL)
	})
	if poolErr != nil {
		t.Fatalf("testutil: connect database: %v", poolErr)
	}
	return pool
}

// CreateAuthUser は、auth.users に最小限の行を足し、その ID を返す。profiles の行は作らない。
// メールアドレスなどの個人情報は入れない（ロールバックで消えるが、テストデータにも含めない決まり）。
func CreateAuthUser(t testing.TB, tx pgx.Tx) pgtype.UUID {
	t.Helper()
	var id pgtype.UUID
	err := tx.QueryRow(context.Background(), `
		insert into auth.users (id, aud, role, created_at, updated_at)
		values (gen_random_uuid(), 'authenticated', 'authenticated', now(), now())
		returning id`).Scan(&id)
	if err != nil {
		t.Fatalf("testutil: insert auth.users: %v", err)
	}
	return id
}

// CreateUser は、auth.users と profiles の行を作り、利用者の ID を返す。
// profiles の列は既定値のまま（ニックネーム未設定、ガイドライン未同意）。
func CreateUser(t testing.TB, tx pgx.Tx) pgtype.UUID {
	t.Helper()
	id := CreateAuthUser(t, tx)
	if _, err := tx.Exec(context.Background(),
		`insert into public.profiles (id) values ($1)`, id); err != nil {
		t.Fatalf("testutil: insert profiles: %v", err)
	}
	return id
}
