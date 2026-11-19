// rls_test.go は、クライアント（supabase-js）から見える範囲が docs/db.md §3 のとおりかを確かめる（DB-11）。
// 開発用 Supabase に対する統合テスト。テストごとのトランザクションの中で、データを作ってから
// anon（ログイン前）・authenticated（ログイン後）の役割に切り替えて確かめる。最後に必ずロールバックする。
package database_test

import (
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chrom9103/air-drop/backend/internal/testutil"
)

// テストの位置（相模原キャンパスのあたり。キャンパスの範囲の判定はしないので、正確でなくてよい）。
const testPoint = `st_setsrid(st_makepoint(139.39, 35.57), 4326)::geography`

// serverOnlyTables は、クライアントからは読めず、Go だけが読み書きするテーブル（docs/db.md §3）。
var serverOnlyTables = []string{"drops", "catches", "o2_events", "reports", "user_last_positions"}

// asRole は、セーブポイントの中で role（anon か authenticated）に切り替えて fn を呼ぶ。
// userID が Valid なら、auth.uid() がその ID を返すようにする（ログインした利用者のトークンの代わり）。
// 終わったらセーブポイントを取り消すので、役割の切り替えも、fn の中のエラーも、外のトランザクションに残らない。
func asRole(t *testing.T, tx pgx.Tx, role string, userID pgtype.UUID, fn func(sp pgx.Tx)) {
	t.Helper()
	if role != "anon" && role != "authenticated" {
		t.Fatalf("unknown role %q", role)
	}
	ctx := context.Background()
	sp, err := tx.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sp.Rollback(ctx) }()

	if userID.Valid {
		claims := fmt.Sprintf(`{"sub":"%s","role":"%s"}`, uuid.UUID(userID.Bytes), role)
		if _, err := sp.Exec(ctx, `select set_config('request.jwt.claims', $1, true)`, claims); err != nil {
			t.Fatal(err)
		}
	}
	// role は上で確かめた定数だけなので、文字列に埋め込んでよい（set role は $1 を使えない）
	if _, err := sp.Exec(ctx, "set local role "+role); err != nil {
		t.Fatal(err)
	}
	fn(sp)
}

// count は、q の結果の件数を返す。
func count(t *testing.T, q pgx.Tx, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := q.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

// createDrop は、user の Drop を作り、その ID を返す。トリガーで drop_markers にも写る。
func createDrop(t *testing.T, tx pgx.Tx, user pgtype.UUID, expiresIn string) pgtype.UUID {
	t.Helper()
	var id pgtype.UUID
	err := tx.QueryRow(context.Background(), `
		insert into public.drops (author_id, display_name, location, display_location, body_text, expires_at)
		values ($1, 'テスト', `+testPoint+`, `+testPoint+`, 'テストの本文', now() + $2::interval)
		returning id`, user, expiresIn).Scan(&id)
	if err != nil {
		t.Fatalf("insert drops: %v", err)
	}
	return id
}

// TestRLS_EnabledOnAllTables は、public のすべてのテーブルで RLS が有効なことを確かめる。
// テーブルを足したときに RLS を付け忘れると、クライアントから全件読めてしまうため。
func TestRLS_EnabledOnAllTables(t *testing.T) {
	tx := testutil.NewTx(t)
	rows, err := tx.Query(context.Background(), `
		select c.relname
		from pg_class c join pg_namespace n on n.oid = c.relnamespace
		where n.nspname = 'public' and c.relkind = 'r' and not c.relrowsecurity
		order by c.relname`)
	if err != nil {
		t.Fatal(err)
	}
	disabled, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	if len(disabled) > 0 {
		t.Errorf("RLS が無効なテーブルがあります: %v", disabled)
	}
}

// TestRLS_OnlyExpectedPolicies は、ポリシーが docs/db.md §3 の3つ（読み取りだけ）以外にないことを確かめる。
// 書き込みのポリシーや、新しい読み取りのポリシーをうっかり足したときに気づけるようにする。
func TestRLS_OnlyExpectedPolicies(t *testing.T) {
	tx := testutil.NewTx(t)
	rows, err := tx.Query(context.Background(), `
		select tablename || ' ' || policyname || ' ' || cmd || ' ' || array_to_string(roles, ',')
		from pg_policies
		where schemaname = 'public'
		order by 1`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"campus campus_select_all SELECT authenticated",
		"drop_markers markers_select SELECT authenticated",
		"profiles profiles_select_own SELECT authenticated",
	}
	if !slices.Equal(got, want) {
		t.Errorf("policies =\n%v\nwant\n%v", got, want)
	}
}

// TestRLS_ServerOnlyTablesAreHidden は、ログイン前・ログイン後のどちらからも、
// drops などの Go だけのテーブルが1件も読めないことを確かめる。
func TestRLS_ServerOnlyTablesAreHidden(t *testing.T) {
	tx := testutil.NewTx(t)
	ctx := context.Background()
	user := testutil.CreateUser(t, tx)
	drop := createDrop(t, tx, user, "1 day")

	// どのテーブルにも、この利用者の行を1件ずつ作る
	setup := []struct {
		sql  string
		args []any
	}{
		{`insert into public.catches (user_id, drop_id) values ($1, $2)`, []any{user, drop}},
		{`insert into public.o2_events (user_id, drop_id, added_seconds) values ($1, $2, 10800)`, []any{user, drop}},
		{`insert into public.reports (reporter_id, drop_id, reason) values ($1, $2, 'other')`, []any{user, drop}},
		{`insert into public.user_last_positions (user_id, location, accuracy_m, recorded_at)
		  values ($1, ` + testPoint + `, 10, now())`, []any{user}},
	}
	for _, s := range setup {
		if _, err := tx.Exec(ctx, s.sql, s.args...); err != nil {
			t.Fatalf("setup %q: %v", s.sql, err)
		}
	}
	for _, table := range serverOnlyTables {
		// 対照：サービス権限（テストの接続）からは見える。0件で通ってしまうのを防ぐ
		if n := count(t, tx, "select count(*) from public."+table); n == 0 {
			t.Fatalf("%s: テストのデータが入っていません", table)
		}
		for _, c := range []struct {
			name string
			role string
			user pgtype.UUID
		}{
			{"ログイン前", "anon", pgtype.UUID{}},
			{"ログイン後（本人）", "authenticated", user},
		} {
			t.Run(table+"/"+c.name, func(t *testing.T) {
				asRole(t, tx, c.role, c.user, func(sp pgx.Tx) {
					if n := count(t, sp, "select count(*) from public."+table); n != 0 {
						t.Errorf("%d 件読めてしまいます", n)
					}
				})
			})
		}
	}
}

// TestRLS_DropMarkers は、光の粒がログイン後だけ見え、期限切れのものは見えないことを確かめる。
func TestRLS_DropMarkers(t *testing.T) {
	tx := testutil.NewTx(t)
	user := testutil.CreateUser(t, tx)
	live := createDrop(t, tx, user, "1 day")
	expired := createDrop(t, tx, user, "-1 minute")
	const q = `select count(*) from public.drop_markers where drop_id = any($1)`
	ids := []pgtype.UUID{live, expired}

	asRole(t, tx, "anon", pgtype.UUID{}, func(sp pgx.Tx) {
		if n := count(t, sp, q, ids); n != 0 {
			t.Errorf("ログイン前: %d 件見えます。0 件のはず", n)
		}
	})
	asRole(t, tx, "authenticated", user, func(sp pgx.Tx) {
		if n := count(t, sp, q, ids); n != 1 {
			t.Errorf("ログイン後: %d 件見えます。期限内の 1 件だけのはず", n)
		}
	})
}

// TestRLS_Profiles は、profiles が自分の行だけ見えることを確かめる。
func TestRLS_Profiles(t *testing.T) {
	tx := testutil.NewTx(t)
	me := testutil.CreateUser(t, tx)
	other := testutil.CreateUser(t, tx)
	const q = `select count(*) from public.profiles where id = any($1)`
	ids := []pgtype.UUID{me, other}

	asRole(t, tx, "anon", pgtype.UUID{}, func(sp pgx.Tx) {
		if n := count(t, sp, q, ids); n != 0 {
			t.Errorf("ログイン前: %d 件見えます。0 件のはず", n)
		}
	})
	asRole(t, tx, "authenticated", me, func(sp pgx.Tx) {
		if n := count(t, sp, q, ids); n != 1 {
			t.Errorf("ログイン後: %d 件見えます。自分の 1 件だけのはず", n)
		}
		if n := count(t, sp, `select count(*) from public.profiles where id = $1`, other); n != 0 {
			t.Error("他人の行が見えます")
		}
	})
}

// TestRLS_Campus は、キャンパスの範囲がログイン後だけ見えることを確かめる。
// docs/db.md §3 は「全件」としているが、地図（B1）はログイン後の画面なので、ログイン前には見せない。
func TestRLS_Campus(t *testing.T) {
	tx := testutil.NewTx(t)
	user := testutil.CreateUser(t, tx)
	if n := count(t, tx, `select count(*) from public.campus`); n == 0 {
		t.Skip("campus の行がまだないので飛ばします（境界データの投入後に確かめる）")
	}

	asRole(t, tx, "anon", pgtype.UUID{}, func(sp pgx.Tx) {
		if n := count(t, sp, `select count(*) from public.campus`); n != 0 {
			t.Errorf("ログイン前: %d 件見えます", n)
		}
	})
	asRole(t, tx, "authenticated", user, func(sp pgx.Tx) {
		if n := count(t, sp, `select count(*) from public.campus`); n == 0 {
			t.Error("ログイン後なのに見えません")
		}
	})
}

// TestRLS_ClientCannotWrite は、ログイン後の利用者でも、どのテーブルも書き換えられないことを確かめる。
// update と delete は RLS で対象が 0 行になり、insert はエラーになる。
func TestRLS_ClientCannotWrite(t *testing.T) {
	tx := testutil.NewTx(t)
	user := testutil.CreateUser(t, tx)
	drop := createDrop(t, tx, user, "1 day")
	ctx := context.Background()

	writes := []struct {
		name string
		sql  string
		args []any
	}{
		{"profiles を書き換える", `update public.profiles set role = 'admin' where id = $1`, []any{user}},
		{"drops を書き換える", `update public.drops set expires_at = now() + interval '30 days' where id = $1`, []any{drop}},
		{"drops を消す", `delete from public.drops where id = $1`, []any{drop}},
		{"drop_markers を書き換える", `update public.drop_markers set expires_at = now() + interval '30 days' where drop_id = $1`, []any{drop}},
		{"drop_markers を消す", `delete from public.drop_markers where drop_id = $1`, []any{drop}},
	}
	for _, w := range writes {
		t.Run(w.name, func(t *testing.T) {
			asRole(t, tx, "authenticated", user, func(sp pgx.Tx) {
				tag, err := sp.Exec(ctx, w.sql, w.args...)
				if err == nil && tag.RowsAffected() != 0 {
					t.Errorf("%d 行を書き換えられてしまいます", tag.RowsAffected())
				}
			})
		})
	}

	t.Run("drops に行を足す", func(t *testing.T) {
		asRole(t, tx, "authenticated", user, func(sp pgx.Tx) {
			_, err := sp.Exec(ctx, `
				insert into public.drops (author_id, display_name, location, display_location, body_text)
				values ($1, 'テスト', `+testPoint+`, `+testPoint+`, 'テストの本文')`, user)
			if err == nil {
				t.Error("クライアントから Drop を作れてしまいます")
			}
		})
	})
}
