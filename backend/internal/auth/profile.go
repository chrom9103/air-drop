package auth

import (
	"context"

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
