// Package account は、アカウント削除（DELETE /v1/me）のエンドポイントを持つ（docs/api/v1/me.md）。
//
// /v1/me の他の操作（状態の取得、同意、ニックネーム）は internal/me にある。アカウント削除は、
// profiles ではなく Supabase Auth の管理 API（internal/authadmin）を使うので、依存の違う別のパッケージにする。
//
// API-10-0 は骨組み（登録、仮のハンドラー）だけ。処理は API-10-1 で書く。
package account

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/chrom9103/air-drop/backend/internal/auth"
)

// UserDeleter は、Supabase Auth の利用者の削除。本番は *authadmin.Client。テストでは偽物を渡せる。
// 利用者がいなければ authadmin.ErrUserNotFound を返す。
type UserDeleter interface {
	DeleteUser(ctx context.Context, id uuid.UUID) error
}

// Handler は、DELETE /v1/me を持つ。
type Handler struct {
	// users は、Supabase Auth の利用者を消す。
	users UserDeleter
}

// New は、依存を持つ Handler を返す。
func New(users UserDeleter) *Handler {
	return &Handler{users: users}
}

// Register は、DELETE /v1/me を api に登録する。
// 成功時のレスポンスは未定（docs/api/README.md §6）なので、仮で 204 No Content（本文なし）にする。
// 未同意の利用者に使わせるかも未決なので、今の規則（Agreed 以外の条件はなし）どおり 403 guidelines_required にする。
func (h *Handler) Register(api huma.API) {
	huma.Register(api, auth.Require(huma.Operation{
		OperationID:   "delete-me",
		Method:        http.MethodDelete,
		Path:          "/v1/me",
		DefaultStatus: http.StatusNoContent,
		Summary:       "アカウントを削除する",
		Description: "ガイドラインに同意してから使える（未同意なら 403 guidelines_required。未同意で使えるようにするかは未決）。" +
			"Supabase の管理 API で利用者を削除し、連鎖削除でその人のデータをすべて消す。画像・音声のファイルは、削除待ちに入れて後で消す。" +
			"成功時のレスポンスは未定で、仮で 204 No Content（本文なし）を返す。",
		Tags: []string{"me"},
	}, auth.Agreed), h.deleteMe)
}

// deleteMe は、自分のアカウントを削除する（API-10-1 で書く）。
//
// TODO(API-10-1)：
//   - 自分の利用者 ID を auth.UserID で取り出し、h.users.DeleteUser で Supabase Auth から消す。
//     auth.users の行が消えると、profiles → drops などが連鎖で消える。drops が消えるとき、画像・音声のパスは
//     DB のトリガー（drops_enqueue_cleanup、DB-09）が storage_cleanup に入れるので、ここで Storage を呼ばなくてよい。
//   - authadmin.ErrUserNotFound（すでに消えている）をどう扱うかを決める。
//   - それ以外の失敗は 500（原因の err を付ける）。クライアントの切断は、書き出すときに problem が 499 にする。
func (h *Handler) deleteMe(_ context.Context, _ *struct{}) (*struct{}, error) {
	return nil, huma.Error501NotImplemented("not implemented")
}
