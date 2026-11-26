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

// Pool は、パッケージのテストで共有する接続プールを返す。
// ふつうの統合テストは NewTx を使い、データをコミットしない。Pool は、同時に動く2つのトランザクションを
// 確かめるテスト（行ロックなど）のように、コミットしないと再現できないものだけが使う。
// コミットしたデータは、CleanupUsers で必ず消す。開発用 Supabase は共有で、drop_markers は Realtime で配信されるので、
// テストの Drop がしばらく地図に出ることがある。
func Pool(t testing.TB) *pgxpool.Pool {
	t.Helper()
	return sharedPool(t)
}

// CleanupUsers は、テストの終わりに、auth.users から利用者 ids を消す。
// profiles と、そこにつながる行（drops・drop_markers・catches・o2_events・user_last_positions など）も cascade で消える。
// コミットする前に呼んでおけば、テストが途中で失敗しても消える。
func CleanupUsers(t testing.TB, ids ...pgtype.UUID) {
	t.Helper()
	p := sharedPool(t)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()
		if _, err := p.Exec(ctx, `delete from auth.users where id = any($1)`, ids); err != nil {
			t.Errorf("testutil: delete committed users: %v", err)
		}
	})
}
