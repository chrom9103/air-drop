package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/chrom9103/air-drop/backend/internal/problem"
)

// SchemeName は、OpenAPI に載せる認証方式の名前。各エンドポイントの Security で使う。
const SchemeName = "bearer"

// ensureProfileTimeout は、profiles の行を用意する DB の呼び出しを待つ上限。
// DB や pooler が応答しないときに、リクエストと接続が止まったままにならないようにする。
const ensureProfileTimeout = 5 * time.Second

// Level は、エンドポイントに必要な認可レベル（docs/api/README.md §2）。
// 上のレベルは下のレベルの条件を含む（Agreed なら Authenticated も要る）。
type Level int

const (
	// Authenticated は、有効な Supabase のアクセストークンがあること。満たさなければ 401 unauthorized。
	Authenticated Level = iota + 1
	// Agreed は、ガイドラインに同意していること。満たさなければ 403 guidelines_required。
	Agreed
)

// levelMetadataKey は、Operation.Metadata に認可レベルを入れるキー。
const levelMetadataKey = "auth.level"

// Require は、op に認可レベルを付けて返す。Security（bearer）を宣言し、OpenAPI に載せる。
// 確かめるのは Middleware が行う。
func Require(op huma.Operation, level Level) huma.Operation {
	op.Security = []map[string][]string{{SchemeName: {}}}
	metadata := make(map[string]any, len(op.Metadata)+1)
	for k, v := range op.Metadata {
		metadata[k] = v
	}
	metadata[levelMetadataKey] = level
	op.Metadata = metadata
	return op
}

type userIDKey struct{}

type profileKey struct{}

// UserID は、認証済みの利用者IDを context から取り出す。認証のないエンドポイントでは ok が false。
func UserID(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(userIDKey{}).(uuid.UUID)
	return id, ok
}

// ProfileFrom は、認証済みの利用者の profiles の行（認証の時点のもの）を context から取り出す。
// 認証のないエンドポイントでは ok が false。
func ProfileFrom(ctx context.Context) (Profile, bool) {
	p, ok := ctx.Value(profileKey{}).(Profile)
	return p, ok
}

// Middleware は、Security で bearer を宣言したエンドポイントだけ、トークンを確かめ、
// その利用者の profiles の行を用意して読み、認可レベル（Require）を確かめる。
// 利用者IDと profiles の行は context に入れる（UserID、ProfileFrom）。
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

		// 3. profiles の行を用意して読む。cancel は next より前に呼び、期限のタイマーを後続の処理まで持ち越さない
		ensureCtx, cancel := context.WithTimeout(ctx.Context(), ensureProfileTimeout)
		profile, err := profiles.EnsureProfile(ensureCtx, id)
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

		// 4. 認可レベルを確かめる
		if requiredLevel(ctx.Operation()) >= Agreed && !profile.Agreed() {
			problem.WriteHuma(ctx, problem.GuidelinesRequired, "guidelines agreement required")
			return
		}

		ctx = huma.WithValue(ctx, userIDKey{}, id)
		next(huma.WithValue(ctx, profileKey{}, profile))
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

// requiredLevel は、op に付けた認可レベルを返す。Require を使わずに Security だけを宣言したものは Authenticated。
func requiredLevel(op *huma.Operation) Level {
	if level, ok := op.Metadata[levelMetadataKey].(Level); ok {
		return level
	}
	return Authenticated
}
