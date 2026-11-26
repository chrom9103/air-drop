// Package account は、アカウント削除（DELETE /v1/me）のエンドポイントを持つ（docs/api/v1/me.md）。
//
// /v1/me の他の操作（状態の取得、同意、ニックネーム）は internal/me にある。アカウント削除は、
// profiles ではなく Supabase Auth の管理 API（internal/authadmin）を使うので、依存の違う別のパッケージにする。
//
// 画像・音声のファイルは Storage を呼ばずに、drops の削除のトリガー（drops_enqueue_cleanup、DB-09）が
// storage_cleanup に入れたものを、ファイル掃除（POST /internal/storage-cleanup、API-11）が後で消す。
package account

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/chrom9103/air-drop/backend/internal/auth"
	"github.com/chrom9103/air-drop/backend/internal/authadmin"
	"github.com/chrom9103/air-drop/backend/internal/problem"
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
// ガイドラインに未同意の利用者も退会できるよう、auth.Authenticated で登録する（同意を確かめない。#183）。
// 成功は 204 No Content（本文なし）。Supabase の管理 API が「利用者がいない」と返したら 404 not_found（docs/api/v1/me.md）。
func (h *Handler) Register(api huma.API) {
	huma.Register(api, auth.Require(huma.Operation{
		OperationID:   "delete-me",
		Method:        http.MethodDelete,
		Path:          "/v1/me",
		DefaultStatus: http.StatusNoContent,
		Summary:       "アカウントを削除する",
		Description: "ログインしていれば使える（ガイドラインに未同意でもよい）。" +
			"Supabase の管理 API で利用者を削除し、連鎖削除でその人のデータをすべて消す。画像・音声のファイルは、削除待ちに入れて後で消す。" +
			"すでに利用者が消えていれば 404 not_found（別の端末から同時に退会したときなど）。" +
			"成功は 204 No Content（本文なし）。",
		Tags:   []string{"me"},
		Errors: []int{http.StatusNotFound},
	}, auth.Authenticated), h.deleteMe)
}

// エラーの detail（利用者には見せない。docs/api/README.md §5）。
const msgUserNotFound = "user not found"

// deleteMe は、自分のアカウントを削除する（API-10-1。docs/api/v1/me.md）。
//
//   - 自分の利用者 ID で、Supabase Auth の管理 API（h.users.DeleteUser）から利用者を消す。auth.users の行が消えると、
//     profiles → drops・catches・o2_events・reports・user_last_positions が連鎖で消える（reports.reviewed_by は null になる）
//   - 画像・音声のファイルは、drops が消えるときにトリガー（drops_enqueue_cleanup）が storage_cleanup に入れるので、
//     ここでは Storage を呼ばない。Drop に付けなかったファイルは残る（docs/api/v1/uploads.md の未決事項）
//   - DB のトランザクションは使わない（消すのは Supabase Auth で、連鎖削除はその中で1度に行われる）
//   - authadmin.ErrUserNotFound（すでに消えている）は 404 not_found。それ以外の失敗は 500（原因の err を付ける。
//     authadmin のエラーは URL・利用者 ID・キーを含まない）。クライアントの切断は、書き出すときに problem が 499 にする
func (h *Handler) deleteMe(ctx context.Context, _ *struct{}) (*struct{}, error) {
	userID, ok := auth.UserID(ctx)
	if !ok {
		// Require を付けているので、ここには来ない（ミドルウェアの付け忘れ）
		return nil, problem.OrInternal(errors.New("account: user id is not in context"))
	}
	if err := h.users.DeleteUser(ctx, userID); errors.Is(err, authadmin.ErrUserNotFound) {
		return nil, problem.New(problem.NotFound, msgUserNotFound)
	} else if err != nil {
		return nil, problem.OrInternal(err)
	}
	// 本文のない出力を返す（Huma が DefaultStatus の 204 を書く）
	return &struct{}{}, nil
}
