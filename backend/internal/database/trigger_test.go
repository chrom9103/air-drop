// trigger_test.go は、Supabase Auth からの連鎖削除（アカウント削除）で動くトリガーが、Auth のロールでも書き込めることを確かめる（DB-14）。
// 開発用 Supabase に対する統合テスト。テストごとのトランザクションの中で動かし、最後にロールバックする。
// DATABASE_URL がなければ、手元では飛ばす（testutil.NewTx）。
package database_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/chrom9103/air-drop/backend/internal/testutil"
)

// cascadeTriggerFunctions は、auth.users の削除の連鎖（profiles → drops）で動くトリガー関数。
// Auth は自分のロール（supabase_auth_admin）で消すので、どれも security definer にして、関数の所有者の権限で書き込む。
// drops にトリガーを足したら、ここにも足す。
var cascadeTriggerFunctions = []string{"enqueue_storage_cleanup", "sync_drop_marker"}

// TestTriggers_SecurityDefiner は、連鎖削除で動くトリガー関数が security definer で、search_path を空にしていることを確かめる。
// Auth のロールに切り替えられない環境でも、これで付け忘れを見つけられる。
func TestTriggers_SecurityDefiner(t *testing.T) {
	tx := testutil.NewTx(t)
	for _, name := range cascadeTriggerFunctions {
		t.Run(name, func(t *testing.T) {
			var definer bool
			var config []string
			err := tx.QueryRow(context.Background(), `
				select p.prosecdef, coalesce(p.proconfig, '{}')
				from pg_proc p join pg_namespace n on n.oid = p.pronamespace
				where n.nspname = 'public' and p.proname = $1`, name).Scan(&definer, &config)
			if err != nil {
				t.Fatalf("関数 %s を読めません: %v", name, err)
			}
			if !definer {
				t.Errorf("%s が security definer ではありません（Auth からの連鎖削除で権限が足りない）", name)
			}
			if !slices.Contains(config, `search_path=""`) {
				t.Errorf("%s の search_path が空ではありません（proconfig = %v）", name, config)
			}
		})
	}
}

// TestTriggers_AuthCascadeEnqueuesCleanup は、Auth のロール（supabase_auth_admin）で auth.users を消したとき、
// 連鎖で消えた Drop の画像・音声のパスが storage_cleanup に入ることを確かめる（本物のアカウント削除と同じ経路）。
// 接続しているロールが supabase_auth_admin に切り替えられなければ飛ばす（上の TestTriggers_SecurityDefiner で確かめる）。
func TestTriggers_AuthCascadeEnqueuesCleanup(t *testing.T) {
	tx := testutil.NewTx(t)
	ctx := context.Background()
	user := testutil.CreateUser(t, tx)
	const image, audio = "trigger-test/image.webp", "trigger-test/audio.webm"
	testutil.CreateDrop(t, tx, testutil.DropSpec{Author: user, ImagePath: image, AudioPath: audio, AudioDurationMS: 4000})

	sp, err := tx.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sp.Rollback(ctx) }()
	if _, err := sp.Exec(ctx, "set local role supabase_auth_admin"); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "42501" {
			t.Skip("supabase_auth_admin に切り替えられないので飛ばします（TestTriggers_SecurityDefiner で確かめる）")
		}
		t.Fatal(err)
	}
	if _, err := sp.Exec(ctx, `delete from auth.users where id = $1`, user); err != nil {
		t.Fatalf("Auth のロールで auth.users を消せません: %v", err)
	}
	if _, err := sp.Exec(ctx, "reset role"); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{image, audio} {
		if n := count(t, sp, `select count(*) from public.storage_cleanup where path = $1`, path); n != 1 {
			t.Errorf("連鎖で消えた Drop のファイル（%s）が storage_cleanup に入っていません", path)
		}
	}
	if n := count(t, sp, `select count(*) from public.profiles where id = $1`, user); n != 0 {
		t.Error("auth.users を消したのに profiles の行が残っています")
	}
}
