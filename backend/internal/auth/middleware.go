package auth

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/chrom9103/air-drop/backend/internal/problem"
	"github.com/chrom9103/air-drop/backend/internal/profile"
)

// SchemeName は、OpenAPI に載せる認証方式の名前。各エンドポイントの Security で使う。
const SchemeName = "bearer"

// Requirement は、エンドポイントに必要な認可の条件（docs/api/README.md §2）。
// 条件はビットで表し、| で組み合わせる。Poster と Active は独立した条件なので、
// 大小の順ではなく、要る条件の集まりとして持つ（例：Drop を置くのは Poster|Active、O2 は Active だけ）。
// Authenticated より上の条件は、どれも Agreed を前提にする（Require が Agreed を足す）。
// 条件を足すときは、定数と rules に1つずつ足す。
type Requirement uint

// Authenticated は、有効な Supabase のアクセストークンがあること。満たさなければ 401 unauthorized。
// 足す条件がないことを表すので、ゼロ値にする。
const Authenticated Requirement = 0

const (
	// Agreed は、ガイドラインに同意していること。
	Agreed Requirement = 1 << iota
	// Poster（nickname_required）と Active（suspended）は、使うエンドポイントの PR で足す。
)

// rule は、認可の条件1つの、確かめ方と、満たさないときに返すエラー。
type rule struct {
	req     Requirement
	allowed func(profile.Profile) bool
	code    problem.Code
	message string
}

// rules は、Authorize が上から順に確かめる条件。最初に満たさなかった条件のエラーを返す。
// 前提になる条件（Agreed）を先に置く。
var rules = []rule{
	{Agreed, profile.Profile.Agreed, problem.GuidelinesRequired, "guidelines agreement required"},
}

// requirementMetadataKey は、Operation.Metadata に認可の条件を入れるキー。
const requirementMetadataKey = "auth.requirement"

// Require は、op に認可の条件 req を付けて返す。Security（bearer）を宣言し、OpenAPI に載せる。
// 確かめるのは Authorize が行う。
// 認証と認可のミドルウェアが返しうるエラーのステータスも op.Errors に足し、OpenAPI に載せる
// （401 unauthorized、レート制限の 429 rate_limited、条件を満たさないときの 403）。
// Huma は op.Errors があると 500 も足す。エンドポイント固有のエラー（400 など）は、呼ぶ側が op.Errors に入れておく。
func Require(op huma.Operation, req Requirement) huma.Operation {
	if req != Authenticated {
		req |= Agreed
	}
	op.Security = []map[string][]string{{SchemeName: {}}}
	op.Errors = appendStatus(op.Errors, http.StatusUnauthorized, http.StatusTooManyRequests)
	if req != Authenticated {
		op.Errors = appendStatus(op.Errors, http.StatusForbidden)
	}
	metadata := make(map[string]any, len(op.Metadata)+1)
	for k, v := range op.Metadata {
		metadata[k] = v
	}
	metadata[requirementMetadataKey] = req
	op.Metadata = metadata
	return op
}

// appendStatus は、errs にない status だけを足した、新しいスライスを返す（呼ぶ側の op.Errors を書き換えない）。
func appendStatus(errs []int, statuses ...int) []int {
	out := slices.Clone(errs)
	for _, s := range statuses {
		if !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	return out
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
func ProfileFrom(ctx context.Context) (profile.Profile, bool) {
	p, ok := ctx.Value(profileKey{}).(profile.Profile)
	return p, ok
}

// CurrentProfile は、ハンドラーで、認証済みの利用者の profiles の行（認証の時点のもの）を context から取り出す。
// Require を付けたエンドポイントなら、認証のミドルウェアが入れているので、必ず取り出せる。
// 取り出せなければ（ミドルウェアを付け忘れた）、そのまま返せる 500 のエラーを返す。
func CurrentProfile(ctx context.Context) (profile.Profile, error) {
	p, ok := ProfileFrom(ctx)
	if !ok {
		return profile.Profile{}, huma.Error500InternalServerError("internal server error",
			errors.New("auth: profile is not in context"))
	}
	return p, nil
}

// Authenticate は、Security で bearer を宣言したエンドポイントだけ、トークンを確かめ、
// 利用者IDを context に入れる（UserID）。DB は使わない。
// Authorize とは分けてあり、間にレート制限を付ける（順番の理由は server.New）。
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
// 認可の条件（Require、rules）を確かめる。profiles の行は context に入れる（ProfileFrom）。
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
		p, err := profiles.EnsureProfile(ctx.Context(), id)
		if err != nil {
			problem.WriteHumaErr(api, ctx, ProfileError(err))
			return
		}

		// 2. 認可の条件を確かめる
		req := requirement(ctx.Operation())
		for _, r := range rules {
			if req&r.req != 0 && !r.allowed(p) {
				problem.WriteHuma(api, ctx, r.code, r.message)
				return
			}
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

// requirement は、op に付けた認可の条件を返す。Require を使わずに Security だけを宣言したものは Authenticated。
func requirement(op *huma.Operation) Requirement {
	if req, ok := op.Metadata[requirementMetadataKey].(Requirement); ok {
		return req
	}
	return Authenticated
}
