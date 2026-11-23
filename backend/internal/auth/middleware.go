package auth

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/chrom9103/air-drop/backend/internal/problem"
	"github.com/chrom9103/air-drop/backend/internal/profile"
)

// SchemeName は、OpenAPI に載せる認証方式の名前。エンドポイントには直接書かず、Require で付ける。
const SchemeName = "bearer"

// unauthorizedMessage は、401 unauthorized の detail。トークンがない・正しくない・利用者がいない、を区別しない。
const unauthorizedMessage = "missing or invalid access token"

// Requirement は、エンドポイントに必要な認可の条件（docs/api/README.md §2 の認可レベル）。
// Poster と Active は組み合わせて使うので、条件はビットで表し、| で組み合わせる。
// Authenticated 以外の条件は、すべてガイドラインへの同意を前提にする（§2）。Authorize は、
// Agreed のビットの有無にかかわらず、Authenticated 以外なら同意を確かめる。
// 今あるのは Agreed・Admin・Poster。Active（投稿停止中でない、suspended）は第2段階で、使うエンドポイントの PR で足す。
type Requirement uint

const (
	// Authenticated は、有効な Supabase のアクセストークンがあること。満たさなければ 401 unauthorized。
	// 足す条件がないことを表すので、ゼロ値にする。
	Authenticated Requirement = 0
	// Agreed は、ガイドラインに同意していること。満たさなければ 403 guidelines_required。
	Agreed Requirement = 1 << 0
	// Admin は、管理者（profiles.role が admin）であること。満たさなければ 403 forbidden。
	// 管理者も、ガイドラインへの同意が要る。未同意なら、管理者かどうかにかかわらず 403 guidelines_required。
	Admin Requirement = 1 << 1
	// Poster は、ニックネームが設定済みであること（Drop を置く、API-03）。満たさなければ 403 nickname_required。
	// 同意を先に確かめるので、未同意なら、ニックネームの有無にかかわらず 403 guidelines_required。
	Poster Requirement = 1 << 2
)

// requirementMetadataKey は、Operation.Metadata に認可の条件を入れるキー。
const requirementMetadataKey = "auth.requirement"

// Require は、op に認証（Security の bearer）と認可の条件 req を付けて返す。確かめるのは Authenticate と Authorize。
// 認証・認可のミドルウェアが返しうるエラーのステータス（401、レート制限の 429、条件を満たさないときの 403）を
// op.Errors に足し、OpenAPI に載せる。エンドポイント固有のエラー（400 など）は、呼ぶ側が op.Errors に入れておく。
func Require(op huma.Operation, req Requirement) huma.Operation {
	op.Security = []map[string][]string{{SchemeName: {}}}
	errs := []int{http.StatusUnauthorized, http.StatusTooManyRequests}
	if req != Authenticated {
		errs = append(errs, http.StatusForbidden)
	}
	// 呼ぶ側のスライスと map を書き換えないよう、複製してから足す
	op.Errors = slices.Clone(op.Errors)
	for _, s := range errs {
		if !slices.Contains(op.Errors, s) {
			op.Errors = append(op.Errors, s)
		}
	}
	op.Metadata = maps.Clone(op.Metadata)
	if op.Metadata == nil {
		op.Metadata = map[string]any{}
	}
	op.Metadata[requirementMetadataKey] = req
	return op
}

type userIDKey struct{}

type profileKey struct{}

// UserID は、認証済みの利用者IDを context から取り出す。認証のないエンドポイントでは ok が false。
func UserID(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(userIDKey{}).(uuid.UUID)
	return id, ok
}

// CurrentProfile は、ハンドラーで、認証済みの利用者の profiles の行（認可の確認の時点のもの）を context から取り出す。
// Require を付けたエンドポイントなら、Authorize が入れているので、必ず取り出せる。
// 取り出せなければ（ミドルウェアの付け忘れ）、そのまま返せる 500 のエラーを返す。
func CurrentProfile(ctx context.Context) (profile.Profile, error) {
	p, ok := ctx.Value(profileKey{}).(profile.Profile)
	if !ok {
		return profile.Profile{}, huma.Error500InternalServerError("internal server error",
			errors.New("auth: profile is not in context"))
	}
	return p, nil
}

// Authenticate は、Security で bearer を宣言したエンドポイントだけ、トークンを確かめ、
// 利用者IDを context に入れる（UserID）。DB は使わない。
// Authorize とは分け、間にレート制限を付ける（順番の理由は server.New）。
func Authenticate(api huma.API, v Verifier) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		if !requiresAuth(ctx.Operation()) {
			next(ctx)
			return
		}

		// 1. トークンを取り出す
		token, ok := strings.CutPrefix(ctx.Header("Authorization"), "Bearer ")
		if !ok || token == "" {
			_ = huma.WriteErr(api, ctx, http.StatusUnauthorized, unauthorizedMessage)
			return
		}

		// 2. トークンを確かめる。失敗したら、ここで必ず止める
		id, err := v.Verify(ctx.Context(), token)
		if err != nil {
			_ = huma.WriteErr(api, ctx, http.StatusUnauthorized, unauthorizedMessage)
			return
		}

		next(huma.WithValue(ctx, userIDKey{}, id))
	}
}

// Authorize は、Authenticate を通ったエンドポイントで、その利用者の profiles の行を用意して読み、
// 認可の条件（Require）を確かめる。行は context に入れる（CurrentProfile）ので、ハンドラーは読み直さずに使える。
func Authorize(api huma.API, profiles ProfileEnsurer) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		if !requiresAuth(ctx.Operation()) {
			next(ctx)
			return
		}
		id, ok := UserID(ctx.Context())
		if !ok {
			// Authenticate を前に付けていない。認証を飛ばさないよう、ここで止める
			_ = huma.WriteErr(api, ctx, http.StatusInternalServerError, "internal server error",
				errors.New("auth: Authorize is used without Authenticate"))
			return
		}

		// 1. profiles の行を用意して読む（期限は profile.Store が付ける）
		// クライアントの切断は、書き出すときに problem.Transform が 499 にする
		p, err := profiles.EnsureProfile(ctx.Context(), id)
		if err != nil {
			se := ProfileError(err)
			_ = huma.WriteErr(api, ctx, se.GetStatus(), se.Error(), err)
			return
		}

		// 2. 認可の条件を確かめる。Authenticated 以外は、どの条件も同意を前提にする
		req := requirement(ctx.Operation())
		if req != Authenticated && !p.Agreed() {
			problem.WriteHuma(api, ctx, problem.GuidelinesRequired, "guidelines agreement required")
			return
		}
		// 3. 管理者の条件は、同意を確かめた後に確かめる（未同意の利用者には、まず同意を求める）
		if req&Admin != 0 && !p.IsAdmin() {
			problem.WriteHuma(api, ctx, problem.Forbidden, "admin role required")
			return
		}

		// 4. 投稿の条件も、同意を確かめた後に確かめる
		if req&Poster != 0 && p.Nickname == nil {
			problem.WriteHuma(api, ctx, problem.NicknameRequired, "nickname required")
			return
		}

		next(huma.WithValue(ctx, profileKey{}, p))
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

// requirement は、op に付けた認可の条件を返す。
// Require を使わずに Security だけを宣言したものは、付け忘れでも同意の確認を飛ばさないよう Agreed とする。
// 未同意でも使える Authenticated は、Require で明示したときだけ。
func requirement(op *huma.Operation) Requirement {
	if req, ok := op.Metadata[requirementMetadataKey].(Requirement); ok {
		return req
	}
	return Agreed
}

// RequiresAuth は、op が認証（Security の bearer）を宣言しているかを返す。Authenticate と Authorize は、宣言した操作だけを確かめる。
// 全エンドポイントに共通の確認（internal/server のテスト）で、確かめる操作を選ぶのに使う。
func RequiresAuth(op *huma.Operation) bool {
	return requiresAuth(op)
}

// RequirementOf は、Authorize が op に対して確かめる認可の条件を返す（Require を付けていなければ Agreed）。
// 全エンドポイントに共通の確認（internal/server のテスト）で、403 を期待するかを決めるのに使う。
func RequirementOf(op *huma.Operation) Requirement {
	return requirement(op)
}
