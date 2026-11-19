package auth

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/chrom9103/air-drop/backend/internal/profile"
)

// ProfileEnsurer は、認証に成功した利用者の profiles の行を用意し（なければ作り）、その行を返す。
// 利用者がいなければ profile.ErrNotFound を返す。本番は profile.Store。
type ProfileEnsurer interface {
	EnsureProfile(ctx context.Context, userID uuid.UUID) (profile.Profile, error)
}

// ProfileEnsurerFunc は、関数を ProfileEnsurer として使うための型。テストで偽物を作るのに使う。
type ProfileEnsurerFunc func(ctx context.Context, userID uuid.UUID) (profile.Profile, error)

// EnsureProfile は f を呼ぶ。
func (f ProfileEnsurerFunc) EnsureProfile(ctx context.Context, userID uuid.UUID) (profile.Profile, error) {
	return f(ctx, userID)
}

// profileErrorStatus は、profiles の読み書きのエラーに返すステータスと detail を決める。エラーは作らず、ログも出さない。
// クライアントが切断した（ctx が Canceled）なら 499、利用者がいない（profile.ErrNotFound。トークンの確認の後に
// 削除された）なら 401、それ以外は 500。認証のミドルウェアとハンドラーの両方で使い、この対応を1か所にする。
// DB のエラーの文言は返さない。
func profileErrorStatus(ctx context.Context, err error) (int, string) {
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		// サーバーの障害ではないので、5xx として記録しない
		return statusClientClosedRequest, "client closed request"
	case errors.Is(err, profile.ErrNotFound):
		return http.StatusUnauthorized, unauthorizedMessage
	default:
		return http.StatusInternalServerError, "internal server error"
	}
}

// ProfileError は、ハンドラーで、profiles の読み書きのエラーを、そのまま返せるレスポンスのエラーにする。
// 対応は profileErrorStatus。5xx のときは、エラーを作るこの時点で、problem のロガーが原因の型名を1回だけ出す
// （利用者IDは出さない）。返したエラーは作り直さずにそのまま返す。作り直すと、ログが重なる。
// クライアントが切断したときの 499 は、本文が利用者に届かず、5xx としても記録しない。
func ProfileError(ctx context.Context, err error) error {
	status, msg := profileErrorStatus(ctx, err)
	return huma.NewError(status, msg, err)
}
