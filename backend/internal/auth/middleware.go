package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
)

// SchemeName は、OpenAPI に載せる認証方式の名前。各エンドポイントの Security で使う。
const SchemeName = "bearer"

// ensureProfileTimeout は、profiles の行を用意する DB の呼び出しを待つ上限。
// DB や pooler が応答しないときに、リクエストと接続が止まったままにならないようにする。
const ensureProfileTimeout = 5 * time.Second

type userIDKey struct{}

// UserID は、認証済みの利用者IDを context から取り出す。認証のないエンドポイントでは ok が false。
func UserID(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(userIDKey{}).(uuid.UUID)
	return id, ok
}

// Middleware は、Security で bearer を宣言したエンドポイントだけ、トークンを確かめ、
// その利用者の profiles の行を用意する。
func Middleware(api huma.API, v Verifier, profiles ProfileEnsurer) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		if !requiresAuth(ctx.Operation()) {
			next(ctx)
			return
		}

		// 1. トークンを取り出す
		token, ok := strings.CutPrefix(ctx.Header("Authorization"), "Bearer ")
		if !ok || token == "" {
			_ = huma.WriteErr(api, ctx, http.StatusUnauthorized, "missing or invalid access token")
			return
		}

		// 2. トークンを確かめる。失敗したら、ここで必ず止める
		id, err := v.Verify(ctx.Context(), token)
		if err != nil {
			_ = huma.WriteErr(api, ctx, http.StatusUnauthorized, "missing or invalid access token")
			return
		}

		// 3. profiles の行を用意する。cancel は next より前に呼び、期限のタイマーを後続の処理まで持ち越さない
		ensureCtx, cancel := context.WithTimeout(ctx.Context(), ensureProfileTimeout)
		err = profiles.EnsureProfile(ensureCtx, id)
		cancel()
		if err != nil {
			if errors.Is(err, ErrUnknownUser) {
				_ = huma.WriteErr(api, ctx, http.StatusUnauthorized, "missing or invalid access token")
				return
			}
			// 5xx の原因は problem のロガーが型名だけ出す（利用者IDは出さない）
			_ = huma.WriteErr(api, ctx, http.StatusInternalServerError, "internal server error", err)
			return
		}

		next(huma.WithValue(ctx, userIDKey{}, id))
	}
}

func requiresAuth(op *huma.Operation) bool {
	for _, req := range op.Security {
		if _, ok := req[SchemeName]; ok {
			return true
		}
	}
	return false
}
