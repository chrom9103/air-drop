// Package cleanup は、削除待ちのファイルを消す内部 API（POST /internal/storage-cleanup）を持つ（docs/api/v1/internal.md）。
//
// 呼ぶのは GitHub Actions の定期実行（OPS-04）だけ。利用者の JWT ではなく、共有の秘密鍵（INTERNAL_API_SECRET）で
// 認証し（auth.RequireInternal、BE-16）、OpenAPI の仕様書には載せない。
//
// 削除待ちのファイルは、drops の行が消えるとき（期限切れ、アカウント削除など）に、DB のトリガー
// （drops_enqueue_cleanup、DB-09）が storage_cleanup に入れる。
//
// API-11-0 は骨組み（登録、仮のハンドラー）だけ。処理は API-11-1 で書く。
package cleanup

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/chrom9103/air-drop/backend/internal/auth"
	"github.com/chrom9103/air-drop/backend/internal/database"
)

// Path は、ファイル掃除の内部 API のパス。
const Path = auth.InternalPathPrefix + "storage-cleanup"

// Deleter は、Storage のファイルの削除。本番は *storage.Client。テストでは偽物を渡せる。
// paths が空なら Storage を呼ばない。もともとないファイルはエラーにしない。
type Deleter interface {
	Delete(ctx context.Context, paths []string) error
}

// Handler は、POST /internal/storage-cleanup を持つ。
type Handler struct {
	// db は、storage_cleanup の行を読み、消すのに使う（本番は *pgxpool.Pool）。
	db database.DB
	// storage は、Storage のファイルを消す。
	storage Deleter
}

// New は、依存を持つ Handler を返す。
func New(db database.DB, storage Deleter) *Handler {
	return &Handler{db: db, storage: storage}
}

// Register は、POST /internal/storage-cleanup を api に登録する。
// auth.RequireInternal で、OpenAPI に載せず、共有の秘密鍵で認証する（違えば 401 unauthorized）。
// 成功時のレスポンスは未定（docs/api/v1/internal.md）なので、仮で 204 No Content（本文なし）にする。
func (h *Handler) Register(api huma.API) {
	huma.Register(api, auth.RequireInternal(huma.Operation{
		OperationID:   "storage-cleanup",
		Method:        http.MethodPost,
		Path:          Path,
		DefaultStatus: http.StatusNoContent,
		Summary:       "削除待ちのファイルを消す",
		Description: "内部 API（共有の秘密鍵で認証する。OpenAPI には載せない）。" +
			"storage_cleanup のファイルを Storage から消し、その行を削除する。" +
			"成功時のレスポンスは未定で、仮で 204 No Content（本文なし）を返す。",
	}), h.cleanup)
}

// cleanup は、削除待ちのファイルを消す（API-11-1 で書く）。
//
// TODO(API-11-1)：
//   - h.db で storage_cleanup の行（path）を読み、h.storage.Delete で Storage から消し、消した行を削除する。
//     Storage の削除は、もともとないファイルをエラーにしないので、行を消す前に失敗しても、次の回にやり直せる。
//   - 一度に扱う件数の上限と、DB の呼び出しの期限を決める。
//   - 失敗は 500（原因の err を付ける）。クライアントの切断は、書き出すときに problem が 499 にする。
//   - アップロードしたのに投稿されなかったファイルも掃除するかは未決（docs/api/v1/internal.md）。
func (h *Handler) cleanup(_ context.Context, _ *struct{}) (*struct{}, error) {
	return nil, huma.Error501NotImplemented("not implemented")
}
