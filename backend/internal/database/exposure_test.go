// exposure_test.go は、テーブルの RLS（rls_test.go）のほかに、クライアント（supabase-js）から届く口が
// 開いていないことを確かめる（QA-03）。Storage のバケット、Realtime の配信、PostgREST の RPC。
// 開発用 Supabase に対する統合テスト。テストごとのトランザクションの中で確かめ、最後に必ずロールバックする。
package database_test

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chrom9103/air-drop/backend/internal/testutil"
)

// TestExposure_StorageBucketIsPrivate は、画像・音声のバケット drops が非公開で、
// storage.objects にクライアント向けのポリシーがないことを確かめる（DB-10。読み書きは署名付き URL だけ）。
// ダッシュボードでポリシーを足してしまったときに気づけるようにする。
func TestExposure_StorageBucketIsPrivate(t *testing.T) {
	tx := testutil.NewTx(t)
	user := testutil.CreateUser(t, tx)
	ctx := context.Background()

	var public bool
	if err := tx.QueryRow(ctx, `select public from storage.buckets where id = 'drops'`).Scan(&public); err != nil {
		t.Fatalf("バケット drops を読めません（DB-10 のマイグレーションが要ります）: %v", err)
	}
	if public {
		t.Error("バケット drops が公開になっています")
	}

	rows, err := tx.Query(ctx, `
		select policyname from pg_policies
		where schemaname = 'storage' and tablename = 'objects'
		order by 1`)
	if err != nil {
		t.Fatal(err)
	}
	policies, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	if len(policies) > 0 {
		t.Errorf("storage.objects にポリシーがあります: %v", policies)
	}

	// ファイルがあってもなくても、ログイン前・ログイン後のどちらからも 1 件も見えない。
	for _, c := range []struct {
		name string
		role string
		user pgtype.UUID
	}{
		{"ログイン前", "anon", pgtype.UUID{}},
		{"ログイン後", "authenticated", user},
	} {
		t.Run(c.name, func(t *testing.T) {
			asRole(t, tx, c.role, c.user, func(sp pgx.Tx) {
				var n int
				err := sp.QueryRow(ctx, `select count(*) from storage.objects where bucket_id = 'drops'`).Scan(&n)
				if err != nil && !isPermissionDenied(err) {
					t.Fatal(err)
				}
				if err == nil && n != 0 {
					t.Errorf("%d 件見えます", n)
				}
			})
		})
	}
}

// TestExposure_RealtimeOnlyDropMarkers は、Realtime で配信するテーブルが drop_markers だけなことを確かめる（docs/db.md §3）。
func TestExposure_RealtimeOnlyDropMarkers(t *testing.T) {
	tx := testutil.NewTx(t)
	rows, err := tx.Query(context.Background(), `
		select schemaname || '.' || tablename from pg_publication_tables
		where pubname = 'supabase_realtime'
		order by 1`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"public.drop_markers"}; !slices.Equal(got, want) {
		t.Errorf("Realtime で配信するテーブル = %v, want %v", got, want)
	}
}

// TestExposure_NoCallableFunctions は、public の関数のうち、クライアントが PostgREST の RPC（/rest/v1/rpc/...）で
// 呼べるものがないことを確かめる。security definer の関数を呼べると、RLS を通さずに drops などに触れられるため。
// トリガー関数とイベントトリガー関数は、直接呼ぶと PostgreSQL がエラーにする（RPC で呼べない）ので除く。
// 開発用 Supabase には、マイグレーションにない rls_auto_enable（新しいテーブルの RLS を自動で有効にする、
// Supabase のイベントトリガー関数と推定）があり、anon・authenticated に実行の権限が付いているため。
func TestExposure_NoCallableFunctions(t *testing.T) {
	tx := testutil.NewTx(t)
	rows, err := tx.Query(context.Background(), `
		select p.proname from pg_proc p
		join pg_namespace n on n.oid = p.pronamespace
		where n.nspname = 'public'
		  and p.prorettype not in ('pg_catalog.trigger'::regtype, 'pg_catalog.event_trigger'::regtype)
		  and (has_function_privilege('anon', p.oid, 'execute')
		       or has_function_privilege('authenticated', p.oid, 'execute'))
		order by 1`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	if len(got) > 0 {
		t.Errorf("クライアントから呼べる関数があります: %v", got)
	}
}

// TestExposure_NoClientViews は、public にビューがないことを確かめる。ビューは既定で作った人の権限で動き、
// 元のテーブルの RLS を通らずに読めてしまうため（作るなら security_invoker を付け、このテストを見直す）。
func TestExposure_NoClientViews(t *testing.T) {
	tx := testutil.NewTx(t)
	rows, err := tx.Query(context.Background(), `
		select c.relname from pg_class c
		join pg_namespace n on n.oid = c.relnamespace
		where n.nspname = 'public' and c.relkind in ('v', 'm')
		order by 1`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	if len(got) > 0 {
		t.Errorf("public にビューがあります: %v", got)
	}
}
