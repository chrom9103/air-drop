// Package cleanup は、削除待ちのファイルを消す内部 API（POST /internal/storage-cleanup）を持つ（docs/api/v1/internal.md）。
//
// 呼ぶのは GitHub Actions の定期実行（OPS-04）だけ。利用者の JWT ではなく、共有の秘密鍵（INTERNAL_API_SECRET）で
// 認証し（auth.RequireInternal、BE-16）、OpenAPI の仕様書には載せない。
//
// 削除待ちのファイルは、drops の行が消えるとき（期限切れ、アカウント削除など）に、DB のトリガー
// （drops_enqueue_cleanup、DB-09）が storage_cleanup に入れる。
//
// SQL は backend/queries/storage_cleanup.sql に書く。
package cleanup

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/chrom9103/air-drop/backend/internal/auth"
	"github.com/chrom9103/air-drop/backend/internal/database"
	"github.com/chrom9103/air-drop/backend/internal/database/sqlcgen"
	"github.com/chrom9103/air-drop/backend/internal/problem"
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

// 1回に扱う件数と、DB の呼び出しの期限（docs/api/v1/internal.md）。
const (
	// maxRows は、1回に扱う削除待ちのファイルの数。Storage の1回の削除の上限（storage の maxDeleteBatch）に合わせる。
	maxRows = 1000
	// dbTimeout は、DB の呼び出し1回を待つ上限。Storage の呼び出しは、storage.Client の HTTP の期限で切る。
	dbTimeout = 5 * time.Second
)

// cleanup は、削除待ちのファイルを消す（docs/api/v1/internal.md）。
//
//   - storage_cleanup の行を古い順に最大 maxRows 件読み、Storage から消してから、その行を消す
//   - 途中で失敗しても行が残り、次の回にやり直せる（Storage は、もうないファイルをエラーにしない）
//   - 削除待ちがなければ、Storage を呼ばない
//   - 失敗は 500（problem.OrInternal が原因をログに出す。パスは利用者 ID を含むので、エラーに含めない）
//   - 成功は 204 No Content（仮。成功時のレスポンスは未定）
//   - アップロードしたのに投稿されなかったファイルは扱わない（掃除するかは未決）
func (h *Handler) cleanup(ctx context.Context, _ *struct{}) (*struct{}, error) {
	rows, err := h.pending(ctx)
	if err != nil {
		return nil, problem.OrInternal(err)
	}
	if len(rows) == 0 {
		return &struct{}{}, nil
	}

	ids := make([]int64, 0, len(rows))
	paths := make([]string, 0, len(rows))
	seen := make(map[string]bool, len(rows))
	for _, row := range rows {
		ids = append(ids, row.ID)
		// 同じパスが2度入っていても、Storage には1度だけ頼む
		if !seen[row.Path] {
			seen[row.Path] = true
			paths = append(paths, row.Path)
		}
	}
	if err := h.storage.Delete(ctx, paths); err != nil {
		return nil, problem.OrInternal(err)
	}
	if err := h.done(ctx, ids); err != nil {
		return nil, problem.OrInternal(err)
	}
	// 本文のない出力を返す（Huma が DefaultStatus の 204 を書く）
	return &struct{}{}, nil
}

// pending は、削除待ちのファイルの行を、古い順に最大 maxRows 件読む。
func (h *Handler) pending(ctx context.Context) ([]sqlcgen.ListStorageCleanupRow, error) {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	return sqlcgen.New(h.db).ListStorageCleanup(ctx, maxRows)
}

// done は、Storage から消したファイルの行（ids）を消す。
func (h *Handler) done(ctx context.Context, ids []int64) error {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	return sqlcgen.New(h.db).DeleteStorageCleanup(ctx, ids)
}
