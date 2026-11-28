package cleanup

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chrom9103/air-drop/backend/internal/problem"
	"github.com/chrom9103/air-drop/backend/internal/testutil"
)

// ファイル掃除（POST /internal/storage-cleanup）の統合テスト。開発用 Supabase のトランザクションの中で動かし、最後にロールバックする。
// DATABASE_URL がなければ、手元では飛ばす（testutil.NewTx）。
// 開発用 Supabase は共有なので、storage_cleanup には他の行も入りうる。それも偽の Deleter に渡るが、本物の Storage は呼ばない。
// テストで入れるパスは、利用者のいないフォルダのパス（個人に結びつかない値）にする。

// fakeDeleter は、Storage の削除の偽物。頼まれたパスを記録し、err があれば返す。
type fakeDeleter struct {
	calls [][]string
	err   error
}

func (f *fakeDeleter) Delete(_ context.Context, paths []string) error {
	f.calls = append(f.calls, slices.Clone(paths))
	return f.err
}

// deleted は、頼まれたパスをすべて返す。
func (f *fakeDeleter) deleted() []string { return slices.Concat(f.calls...) }

// newPath は、利用者のいないフォルダのパスを返す。
func newPath(ext string) string { return uuid.NewString() + "/" + uuid.NewString() + "." + ext }

// enqueue は、path を storage_cleanup に、入った時刻 at で入れる。
func enqueue(t *testing.T, tx pgx.Tx, path string, at time.Time) {
	t.Helper()
	if _, err := tx.Exec(context.Background(),
		`insert into public.storage_cleanup (path, enqueued_at) values ($1, $2)`, path, at); err != nil {
		t.Fatalf("insert storage_cleanup: %v", err)
	}
}

// pendingCount は、storage_cleanup に path の行が何件あるかを返す。
func pendingCount(t *testing.T, tx pgx.Tx, path string) int {
	t.Helper()
	var n int
	if err := tx.QueryRow(context.Background(),
		`select count(*) from public.storage_cleanup where path = $1`, path).Scan(&n); err != nil {
		t.Fatalf("count storage_cleanup: %v", err)
	}
	return n
}

// clearPending は、トランザクションの中で storage_cleanup を空にする（ロールバックで戻る）。
func clearPending(t *testing.T, tx pgx.Tx) {
	t.Helper()
	if _, err := tx.Exec(context.Background(), `delete from public.storage_cleanup`); err != nil {
		t.Fatalf("delete storage_cleanup: %v", err)
	}
}

// run は、共有の秘密鍵で POST /internal/storage-cleanup を呼ぶ。
func run(t *testing.T, tx pgx.Tx, d Deleter) *httptest.ResponseRecorder {
	t.Helper()
	api := testutil.NewHandlerAPI(t, testutil.FixedProfile(testutil.AgreedProfile()))
	New(tx, d).Register(api)
	return api.Post(Path, testutil.InternalBearer())
}

// 削除待ちのファイルを Storage から消し、その行を消す。同じパスが2度入っていても、Storage には1度だけ頼む。
func TestCleanup(t *testing.T) {
	tx := testutil.NewTx(t)
	image, audio := newPath("webp"), newPath("m4a")
	now := time.Now()
	enqueue(t, tx, image, now)
	enqueue(t, tx, audio, now)
	enqueue(t, tx, image, now)

	d := &fakeDeleter{}
	testutil.ExpectStatus(t, run(t, tx, d), http.StatusNoContent)

	if len(d.calls) != 1 {
		t.Errorf("Delete を %d 回呼びました, want 1", len(d.calls))
	}
	for _, p := range []string{image, audio} {
		if n := countOf(d.deleted(), p); n != 1 {
			t.Errorf("同じパスを Storage に %d 回頼みました, want 1", n)
		}
		if n := pendingCount(t, tx, p); n != 0 {
			t.Errorf("消したファイルの行が %d 件残っています", n)
		}
	}
}

func countOf(s []string, v string) int {
	n := 0
	for _, x := range s {
		if x == v {
			n++
		}
	}
	return n
}

// 削除待ちがなければ、Storage を呼ばずに成功する。
func TestCleanup_Empty(t *testing.T) {
	tx := testutil.NewTx(t)
	clearPending(t, tx)
	testutil.ExpectStatus(t, run(t, tx, noDeleter{t}), http.StatusNoContent)
}

// 1回に扱うのは、古い順に最大 maxRows 件。残りは次の回に消す。
func TestCleanup_Limit(t *testing.T) {
	tx := testutil.NewTx(t)
	clearPending(t, tx)
	base := time.Now()
	paths := make([]string, maxRows+1)
	for i := range paths {
		paths[i] = newPath("webp")
	}
	// 1件ずつ入れると遅いので、まとめて入れる。i 番目は base + i ミリ秒に入ったことにする（最後が一番新しい）
	if _, err := tx.Exec(context.Background(), `
		insert into public.storage_cleanup (path, enqueued_at)
		select p, $2::timestamptz + (i * interval '1 millisecond')
		from unnest($1::text[]) with ordinality as t(p, i)`, paths, base); err != nil {
		t.Fatalf("insert storage_cleanup: %v", err)
	}

	d := &fakeDeleter{}
	testutil.ExpectStatus(t, run(t, tx, d), http.StatusNoContent)

	if got := d.deleted(); len(got) != maxRows || slices.Contains(got, paths[maxRows]) {
		t.Errorf("Storage に %d 件頼みました（一番新しいものを含むか：%v）, want 古い順に %d 件", len(got), slices.Contains(got, paths[maxRows]), maxRows)
	}
	if n := pendingCount(t, tx, paths[maxRows]); n != 1 {
		t.Error("上限を超えた分（一番新しいもの）の行が、次の回のために残っていません")
	}
	if n := pendingCount(t, tx, paths[0]); n != 0 {
		t.Error("一番古いものの行が残っています")
	}

	// 次の回に、残りを消す
	d = &fakeDeleter{}
	testutil.ExpectStatus(t, run(t, tx, d), http.StatusNoContent)
	if got := d.deleted(); !slices.Equal(got, paths[maxRows:]) {
		t.Errorf("次の回に Storage に頼んだ数 = %d, want 1（残りの1件）", len(got))
	}
}

// Storage の削除に失敗したら 500 internal_error で、行は消さない（次の回にやり直せる）。
func TestCleanup_StorageError(t *testing.T) {
	tx := testutil.NewTx(t)
	p := newPath("webp")
	enqueue(t, tx, p, time.Now())

	testutil.CaptureProblemLogs(t)
	testutil.ExpectProblem(t, run(t, tx, &fakeDeleter{err: errors.New("storage: delete failed")}), problem.InternalError)

	if n := pendingCount(t, tx, p); n != 1 {
		t.Error("Storage から消せなかったのに、行を消しました")
	}
}
