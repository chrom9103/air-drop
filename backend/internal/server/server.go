// Package server は、ルーターと Huma の API を組み立て、各リソースのエンドポイントを登録する。
// エンドポイントの定義は持たない。リソースごとのパッケージ（internal/health など）が持つ。
package server

import (
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"

	"github.com/chrom9103/air-drop/backend/internal/auth"
	"github.com/chrom9103/air-drop/backend/internal/database/sqlcgen"
	"github.com/chrom9103/air-drop/backend/internal/health"
	"github.com/chrom9103/air-drop/backend/internal/me"
	"github.com/chrom9103/air-drop/backend/internal/middleware"
	"github.com/chrom9103/air-drop/backend/internal/problem"
	"github.com/chrom9103/air-drop/backend/internal/profile"
	"github.com/chrom9103/air-drop/backend/internal/ratelimit"
)

const (
	apiTitle   = "AirDrop API"
	apiVersion = "1.0.0"
)

// Options は、New に渡す設定。
type Options struct {
	// CORSAllowedOrigins は、CORS で許可するフロントのオリジン。空なら、どれも許可しない。
	CORSAllowedOrigins []string
	// RateLimitPerMinute は、利用者ごとに1分あたりに受け付けるリクエスト数の上限。
	RateLimitPerMinute int
}

// Deps は、エンドポイントが使う依存。OpenAPI の生成では使わないので、ゼロ値でもよい。
type Deps struct {
	// DB は、本番は接続プール、テストはトランザクション。
	DB sqlcgen.DBTX
}

// New は、すべてのエンドポイントを登録した http.Handler を返す。
// アクセスログは chi の層に付け、どのルートにも当たらないリクエストも記録する。
// panic の受け止めはアクセスログの内側に付け、panic したリクエストも 500 として記録する。
// CORS は Huma より前に付け、プリフライト（OPTIONS）を Huma の 404・405 にせず応答する。
// verifier は、Security で bearer を宣言したエンドポイントのトークンを確かめる。
// deps は、各リソースのエンドポイントに渡す。profiles の読み書き（profile.Store）はここで1つだけ作り、
// 認証に成功するたびに行を用意する（なければ作る）ミドルウェアと、エンドポイントの両方に渡す
// （両者が別の DB や別の設定の Store を使わないように）。
func New(logger *slog.Logger, verifier auth.Verifier, deps Deps, opts Options) http.Handler {
	profiles := profile.NewStore(deps.DB)
	return assemble(logger, verifier, profiles, profiles, opts)
}

// assemble は New の中身。ensurer（認証のミドルウェアが使う）を差し替えられるので、テストは DB を使わずに認可を通せる。
// profiles は、エンドポイントが使う。
func assemble(
	logger *slog.Logger,
	verifier auth.Verifier,
	ensurer auth.ProfileEnsurer,
	profiles *profile.Store,
	opts Options,
) http.Handler {
	problem.SetLogger(logger)
	router := chi.NewRouter()
	router.Use(middleware.AccessLog(logger))
	router.Use(middleware.Recover(logger, func(w http.ResponseWriter, _ *http.Request) {
		problem.Write(w, problem.InternalError, "internal server error")
	}))
	router.Use(middleware.CORS(opts.CORSAllowedOrigins))
	api := humachi.New(router, APIConfig())
	// 認証とレート制限はエンドポイントの登録より前に付ける（後に付けると、先に登録したものに効かない）。
	// 順番は、トークンの確認 → レート制限 → profiles の行の読み込みと認可の確認。
	// レート制限は利用者 ID で数えるので、トークンの確認（DB を使わない）の後に付ける。
	// 認可の確認より前に付けるのは、上限を超えたら DB を使わずに断り、認可で断るリクエスト（403 guidelines_required など）も数えるため。
	api.UseMiddleware(auth.Authenticate(api, verifier))
	api.UseMiddleware(ratelimit.Middleware(api, opts.RateLimitPerMinute))
	api.UseMiddleware(auth.Authorize(api, ensurer))
	register(api, profiles)
	router.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		problem.Write(w, problem.NotFound, "not found")
	})
	return router
}

// RegisterAll は、Huma API にすべてのリソースのエンドポイントを登録する。
// OpenAPI の生成（cmd/openapi）では、deps をゼロ値にして呼ぶ。
func RegisterAll(api huma.API, deps Deps) {
	register(api, profile.NewStore(deps.DB))
}

// register は RegisterAll の中身。profiles を受け取るので、New は認証のミドルウェアと同じ Store を渡せる。
func register(api huma.API, profiles *profile.Store) {
	health.Register(api)
	me.New(profiles).Register(api)
}

// APIConfig は Huma の設定を返す。各リソースのテストでも humatest に渡し、本番と同じレスポンスを検査する。
// 認証方式（Bearer の JWT）もここで宣言し、openapi.json に載せる。
func APIConfig() huma.Config {
	config := huma.DefaultConfig(apiTitle, apiVersion)
	config.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		auth.SchemeName: {Type: "http", Scheme: "bearer", BearerFormat: "JWT"},
	}
	return config
}
