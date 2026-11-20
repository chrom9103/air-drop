// Package apiconfig は、本番（internal/server）とテスト（internal/testutil）で共通の、Huma の設定とミドルウェアの順番を持つ。
//
// internal/server はすべてのリソースのパッケージを import するので、リソースのパッケージのテストからは
// server を import できない（import が循環する）。設定とミドルウェアの組み立てだけをこのパッケージに分け、
// ハンドラーのテストでも本番と同じ設定・同じ順番のミドルウェアを使う。
package apiconfig

import (
	"github.com/danielgtaylor/huma/v2"

	"github.com/chrom9103/air-drop/backend/internal/auth"
	"github.com/chrom9103/air-drop/backend/internal/problem"
	"github.com/chrom9103/air-drop/backend/internal/ratelimit"
)

const (
	title   = "AirDrop API"
	version = "1.0.0"
)

// Config は Huma の設定を返す。
// 認証方式（Bearer の JWT）もここで宣言し、openapi.json に載せる。
// 入力の検証のエラーは 400 invalid_request で返すので、OpenAPI のレスポンスもそれに合わせる（problem.DocumentRequestErrors）。
// 5xx の原因のログと、クライアントの切断の 499 は、レスポンスを書き出すときに problem.Transform が1か所で扱う。
func Config() huma.Config {
	config := huma.DefaultConfig(title, version)
	config.Components.SecuritySchemes = map[string]*huma.SecurityScheme{
		auth.SchemeName: {Type: "http", Scheme: "bearer", BearerFormat: "JWT"},
	}
	problem.Configure(&config)
	return config
}

// UseMiddleware は、api に Huma のミドルウェアを本番の順番で付ける。エンドポイントを登録する前に呼ぶ
// （後に付けると、先に登録したものに効かない）。
//
//   - problem.Middleware は、ほかのミドルウェアが書くエラーでも切断を 499 にできるよう、最初に付ける。
//   - 内部 API の認証（auth.AuthenticateInternal）は、その次に付ける。内部 API の操作は Security を持たないので、
//     この後の認証・レート制限・認可は素通りする（利用者の JWT では通らず、利用者ごとの上限にも数えない）。
//   - 認証（auth.Authenticate）→ レート制限 → 認可（auth.Authorize）の順に付ける。
//     レート制限は利用者 ID で数えるので認証の後に付け、上限を超えたリクエストは DB を使わずに断る。
//     認可で断るリクエスト（未同意の 403 など）も、上限に数える。
//
// verifier は、Security で bearer を宣言したエンドポイントのトークンを確かめる。
// profiles は、認証に成功するたびに、その利用者の profiles の行を用意して返す。
// internalAPISecret は、内部 API（/internal/...）の共有の秘密鍵。空なら、内部 API はどんな値でも 401 で断る。
func UseMiddleware(api huma.API, verifier auth.Verifier, profiles auth.ProfileEnsurer, rateLimitPerMinute int, internalAPISecret string) {
	api.UseMiddleware(problem.Middleware)
	api.UseMiddleware(auth.AuthenticateInternal(api, internalAPISecret))
	api.UseMiddleware(auth.Authenticate(api, verifier))
	api.UseMiddleware(ratelimit.Middleware(api, rateLimitPerMinute))
	api.UseMiddleware(auth.Authorize(api, profiles))
}
