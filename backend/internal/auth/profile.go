package auth

import (
	"context"
	"errors"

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

// ProfileError は、profiles の読み書きのエラーを、レスポンスのエラーにする。
// クライアントが切断した（ctx が Canceled）なら 499（5xx として記録しない）、利用者がいない（profile.ErrNotFound。
// トークンの確認の後に削除された）なら 401、それ以外は 500。
// 認証のミドルウェアとハンドラーの両方で使い、この対応を1か所にする。
// DB のエラーの文言は返さない（5xx の原因は problem のロガーが型名だけ出す。利用者IDは出さない）。
func ProfileError(ctx context.Context, err error) huma.StatusError {
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		return huma.NewError(statusClientClosedRequest, "client closed request", err)
	case errors.Is(err, profile.ErrNotFound):
		return huma.Error401Unauthorized(unauthorizedMessage)
	default:
		return huma.Error500InternalServerError("internal server error", err)
	}
}
