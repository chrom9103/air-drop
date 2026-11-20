package cleanup

import (
	"context"
	"net/http"
	"testing"

	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/chrom9103/air-drop/backend/internal/problem"
	"github.com/chrom9103/air-drop/backend/internal/testutil"
)

// noDeleter は、呼ばれたらテストを失敗にする Deleter。
type noDeleter struct{ t *testing.T }

func (n noDeleter) Delete(context.Context, []string) error {
	n.t.Error("Delete must not be called")
	return nil
}

// newTestAPI は、本番と同じ設定とミドルウェア（testutil.NewHandlerAPI）で POST /internal/storage-cleanup を登録した API を作る。
// 共有の秘密鍵の確かめ方そのものは internal/auth のテストが、OpenAPI に載らないことは
// internal/server の endpoints_test.go が確かめるので、ここでは登録のしかたを確かめる。
func newTestAPI(t *testing.T) humatest.TestAPI {
	t.Helper()
	api := testutil.NewHandlerAPI(t, testutil.FixedProfile(testutil.AgreedProfile()))
	New(nil, noDeleter{t}).Register(api)
	return api
}

// TestRegister_Internal は、内部 API として登録し、OpenAPI に載せないことを確かめる。
func TestRegister_Internal(t *testing.T) {
	if _, ok := newTestAPI(t).OpenAPI().Paths[Path]; ok {
		t.Errorf("OpenAPI contains %s, want hidden", Path)
	}
}

// TestRegister_RejectsWithoutSecret は、共有の秘密鍵がない・利用者の JWT のときに、
// ハンドラーと依存を呼ぶ前に 401 unauthorized で断ることを確かめる。
func TestRegister_RejectsWithoutSecret(t *testing.T) {
	cases := []struct {
		name string
		args []any
	}{
		{"秘密鍵がない", nil},
		{"利用者の JWT", []any{testutil.Bearer()}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resp := newTestAPI(t).Post(Path, c.args...)
			testutil.ExpectProblem(t, resp, problem.Unauthorized)
		})
	}
}

// TestRegister_AcceptsSecret は、共有の秘密鍵があれば、認証を通ってハンドラーまで届くことを確かめる。
// ハンドラーは骨組み（API-11-0）なので 501 を返す。処理を書く API-11-1 で、成功（仮で 204）を確かめるテストに書き換える。
func TestRegister_AcceptsSecret(t *testing.T) {
	resp := newTestAPI(t).Post(Path, testutil.InternalBearer())
	if resp.Code != http.StatusNotImplemented {
		t.Errorf("status = %d, want %d", resp.Code, http.StatusNotImplemented)
	}
}
