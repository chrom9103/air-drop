package admin

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/chrom9103/air-drop/backend/internal/problem"
	"github.com/chrom9103/air-drop/backend/internal/storage"
	"github.com/chrom9103/air-drop/backend/internal/testutil"
)

// 管理者の Drop の削除（DELETE /v1/admin/drops/{id}）の統合テスト。開発用 Supabase のトランザクションの中で動かし、
// 最後にロールバックする。DATABASE_URL がなければ、手元では飛ばす（testutil.NewTx）。
// Drop の ID の形（UUID）は Huma の検証なので、admin_test.go の TestInputValidation が確かめる。

// deleteDrop は、管理者として Drop id を削除する。
func (f *reportsFixture) deleteDrop(id uuid.UUID) *httptest.ResponseRecorder {
	f.t.Helper()
	api := newTestAPIWith(f.t, f.tx, &fakeSigner{}, nil)
	return testutil.Send(f.t, api, testutil.Request{Method: http.MethodDelete, Path: "/v1/admin/drops/" + id.String()})
}

// count は、件数を返す SQL を実行する。
func (f *reportsFixture) count(sql string, args ...any) int {
	f.t.Helper()
	var n int
	if err := f.tx.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		f.t.Fatalf("count: %v", err)
	}
	return n
}

// 状態（非表示）や寿命にかかわらず、Drop の行を消す。通報がなくても消せる。
func TestDeleteDrop(t *testing.T) {
	tests := []struct {
		name string
		spec testutil.DropSpec
	}{
		{"表示中", testutil.DropSpec{}},
		{"非表示", testutil.DropSpec{Hidden: true}},
		{"寿命が尽きた", testutil.DropSpec{ExpiresIn: -time.Minute}},
		{"非表示で寿命が尽きた", testutil.DropSpec{Hidden: true, ExpiresIn: -time.Minute}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newReportsFixture(t)
			id := f.drop(tt.spec)

			testutil.ExpectStatus(t, f.deleteDrop(id), http.StatusNoContent)

			if n := f.count(`select count(*) from public.drops where id = $1`, id); n != 0 {
				t.Error("drops の行が残っています")
			}
		})
	}
}

// 削除すると、光の粒・拾った記録・通報は連鎖で消え、画像・音声のパスは削除待ち（storage_cleanup）に入る（DB-09 のトリガー）。
// ほかの Drop は消さない。
func TestDeleteDrop_Cascade(t *testing.T) {
	f := newReportsFixture(t)
	image := storage.NewObjectPath(f.author.Bytes, "webp")
	audio := storage.NewObjectPath(f.author.Bytes, "m4a")
	id := f.drop(testutil.DropSpec{ImagePath: image, AudioPath: audio, AudioDurationMS: 3000})
	f.report(id, "open", time.Minute, nil)
	reader := testutil.CreateUser(t, f.tx)
	if _, err := f.tx.Exec(context.Background(), `insert into public.catches (user_id, drop_id) values ($1, $2)`, reader, id); err != nil {
		t.Fatalf("insert catches: %v", err)
	}
	other := f.drop(testutil.DropSpec{})

	testutil.ExpectStatus(t, f.deleteDrop(id), http.StatusNoContent)

	for name, sql := range map[string]string{
		"光の粒":   `select count(*) from public.drop_markers where drop_id = $1`,
		"拾った記録": `select count(*) from public.catches where drop_id = $1`,
		"通報":    `select count(*) from public.reports where drop_id = $1`,
	} {
		if n := f.count(sql, id); n != 0 {
			t.Errorf("%sが %d 件残っています", name, n)
		}
	}
	for name, p := range map[string]string{"画像": image, "音声": audio} {
		if n := f.count(`select count(*) from public.storage_cleanup where path = $1`, p); n != 1 {
			t.Errorf("storage_cleanup に%sのパスが %d 件（want 1）", name, n)
		}
	}
	if n := f.count(`select count(*) from public.drops where id = $1`, other); n != 1 {
		t.Error("ほかの Drop が消えました")
	}
}

// 存在しない Drop は 404 not_found。
func TestDeleteDrop_NotFound(t *testing.T) {
	f := newReportsFixture(t)
	// 対照：存在する Drop なら消せる（ルートがないときも 404 になるため）
	testutil.ExpectStatus(t, f.deleteDrop(f.drop(testutil.DropSpec{})), http.StatusNoContent)
	testutil.ExpectProblem(t, f.deleteDrop(uuid.New()), problem.NotFound)
}
