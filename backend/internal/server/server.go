// Package server は、ルーターと Huma の API を組み立て、各リソースのエンドポイントを登録する。
// エンドポイントの定義は持たない。リソースごとのパッケージ（internal/health など）が持つ。
package server

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"

	"github.com/chrom9103/air-drop/backend/internal/account"
	"github.com/chrom9103/air-drop/backend/internal/admin"
	"github.com/chrom9103/air-drop/backend/internal/apiconfig"
	"github.com/chrom9103/air-drop/backend/internal/auth"
	"github.com/chrom9103/air-drop/backend/internal/cleanup"
	"github.com/chrom9103/air-drop/backend/internal/database"
	"github.com/chrom9103/air-drop/backend/internal/drop"
	"github.com/chrom9103/air-drop/backend/internal/health"
	"github.com/chrom9103/air-drop/backend/internal/location"
	"github.com/chrom9103/air-drop/backend/internal/me"
	"github.com/chrom9103/air-drop/backend/internal/middleware"
	"github.com/chrom9103/air-drop/backend/internal/problem"
	"github.com/chrom9103/air-drop/backend/internal/upload"
)

// Options は、New に渡す設定。
type Options struct {
	// CORSAllowedOrigins は、CORS で許可するフロントのオリジン。空なら、どれも許可しない。
	CORSAllowedOrigins []string
	// RateLimitPerMinute は、利用者ごとに1分あたりに受け付けるリクエスト数の上限。
	RateLimitPerMinute int
	// InternalAPISecret は、内部 API（/internal/...）の共有の秘密鍵（INTERNAL_API_SECRET）。秘密情報なので、ログに出さない。
	// 空なら、内部 API はどんな値でも 401 で断る。
	InternalAPISecret string
}

// Deps は、New と RegisterAll が受け取る依存。本番は cmd/api が、受け入れテストは acceptance の buildHandler が作る。
//
// エンドポイントが新しい依存を使うときは、ここにフィールドを足し、Validate に確認を足し、cmd/api と buildHandler で値を渡す。
// 依存の一部の操作だけを使うときは、フィールドを足さずに、インターフェース（Profiles・Storage）にメソッドを足す。
// エンドポイントの登録（RegisterAll）では依存を呼ばないので、OpenAPI の生成（cmd/openapi）では空の Deps{} を渡す。
type Deps struct {
	// DB は、エンドポイントがトランザクションを始めるのに使う。本番は *pgxpool.Pool。
	DB database.DB
	// Profiles は、profiles の行の読み書き。認証のミドルウェアと /v1/me が使う。本番は *profile.Store。
	Profiles Profiles
	// Storage は、Supabase Storage の操作。本番は *storage.Client。
	Storage Storage
	// Location は、置く・拾う・O2を送るときの位置の確認（BE-08）。
	Location *location.Checker
	// Blurrer は、Drop を置くときに地図に出す位置をぼかす（BE-09）。
	Blurrer *location.Blurrer
	// AuthAdmin は、Supabase Auth の管理 API（利用者の削除）。アカウント削除が使う。本番は *authadmin.Client。
	AuthAdmin AuthAdmin
}

// Validate は、必須の依存がすべて渡されているかを確かめる。足りなければ、足りないフィールドの名前を並べたエラーを返す。
//
// 本番の起動時（cmd/api）と受け入れテスト（buildHandler）で、New の前に呼ぶ。依存の渡し忘れは、そのエンドポイントを
// 呼んだときに初めて panic（500）になり、/health では気づけないため、リクエストを受ける前に止める。
// New は確かめないので、server のテストは使う依存だけを渡せる。OpenAPI の生成（空の Deps{}）でも呼ばない。
// フィールドを足したら、ここにも確認を足す（直し忘れは TestDeps_ValidateChecksEveryField が見つける）。
// 型付きの nil（nil のポインターを入れたインターフェース）は見分けない。
func (d Deps) Validate() error {
	var missing []string
	if d.DB == nil {
		missing = append(missing, "DB")
	}
	if d.Profiles == nil {
		missing = append(missing, "Profiles")
	}
	if d.Storage == nil {
		missing = append(missing, "Storage")
	}
	if d.Location == nil {
		missing = append(missing, "Location")
	}
	if d.Blurrer == nil {
		missing = append(missing, "Blurrer")
	}
	if d.AuthAdmin == nil {
		missing = append(missing, "AuthAdmin")
	}
	if len(missing) > 0 {
		return errors.New("server: missing dependencies: " + strings.Join(missing, ", "))
	}
	return nil
}

// Profiles は、profiles の行の読み書き。認証のミドルウェア（auth.ProfileEnsurer）と、
// /v1/me のハンドラー（me.Profiles）が使う。本番は profile.Store。テストでは偽物を渡せる。
type Profiles interface {
	auth.ProfileEnsurer
	me.Profiles
}

// Storage は、エンドポイントが使う Supabase Storage の操作。本番は storage.Client。テストでは偽物を渡せる。
// 新しいエンドポイントが Storage の別の操作（読み取り用の URL、ファイルの削除など）を使うときは、ここに足す。
type Storage interface {
	upload.Signer
	drop.ReadSigner
	cleanup.Deleter
}

// AuthAdmin は、エンドポイントが使う Supabase Auth の管理 API の操作。本番は authadmin.Client。テストでは偽物を渡せる。
type AuthAdmin interface {
	account.UserDeleter
}

// New は、すべてのエンドポイントを登録した http.Handler を返す。
// アクセスログは chi の層に付け、どのルートにも当たらないリクエストも記録する。
// panic の受け止めはアクセスログの内側に付け、panic したリクエストも 500 として記録する。
// CORS は Huma より前に付け、プリフライト（OPTIONS）を Huma の 404・405 にせず応答する。
// verifier は、Security で bearer を宣言したエンドポイントのトークンを確かめる。
// deps.Profiles は、認証に成功するたびに、その利用者の profiles の行を用意して返す（なければ DB に作る）。
// Huma のミドルウェアは、エラーの書き出し（problem.Middleware）→ 認証 → レート制限 → 認可の順に付ける。
// 順番とその理由は apiconfig.UseMiddleware にある（ハンドラーのテストも同じ関数で付ける）。
func New(logger *slog.Logger, verifier auth.Verifier, deps Deps, opts Options) http.Handler {
	problem.SetLogger(logger)
	router := chi.NewRouter()
	router.Use(middleware.AccessLog(logger))
	router.Use(middleware.Recover(logger, func(w http.ResponseWriter, _ *http.Request) {
		problem.Write(w, problem.InternalError, "internal server error")
	}))
	router.Use(middleware.CORS(opts.CORSAllowedOrigins))
	api := humachi.New(router, apiconfig.Config())
	// ミドルウェアの順番は、ハンドラーのテスト（testutil.NewHandlerAPI）と共通にするため apiconfig が決める
	apiconfig.UseMiddleware(api, verifier, deps.Profiles, opts.RateLimitPerMinute, opts.InternalAPISecret)
	RegisterAll(api, deps)
	router.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		problem.Write(w, problem.NotFound, "not found")
	})
	return router
}

// RegisterAll は、Huma API にすべてのリソースのエンドポイントを登録する。
// deps.Profiles は、認証のミドルウェアと同じものを渡す（server.New）。
// 登録では依存を呼ばないので、OpenAPI の生成では空の Deps{} でよい。
func RegisterAll(api huma.API, deps Deps) {
	health.Register(api)
	me.New(deps.Profiles).Register(api)
	upload.New(deps.Storage).Register(api)
	drop.New(deps.DB, deps.Location, deps.Blurrer, deps.Storage).Register(api)
	account.New(deps.AuthAdmin).Register(api)
	admin.New(deps.DB, deps.Storage).Register(api)
	cleanup.New(deps.DB, deps.Storage).Register(api)
}
