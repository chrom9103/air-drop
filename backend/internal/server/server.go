// Package server は、ルーターと Huma の API を組み立て、各リソースのエンドポイントを登録する。
// エンドポイントの定義は持たない。リソースごとのパッケージ（internal/health など）が持つ。
package server

import (
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"

	"github.com/chrom9103/air-drop/backend/internal/health"
	"github.com/chrom9103/air-drop/backend/internal/middleware"
)

const (
	apiTitle   = "AirDrop API"
	apiVersion = "1.0.0"
)

// New は、すべてのエンドポイントを登録した http.Handler を返す。
// アクセスログは chi の層に付け、どのルートにも当たらないリクエストも記録する。
// panic の受け止めはアクセスログの内側に付け、panic したリクエストも 500 として記録する。
func New(logger *slog.Logger) http.Handler {
	router := chi.NewRouter()
	// chi はルートを登録したあとに Use を呼べず、humachi.New は作るときに /openapi などのルートを登録する。
	// そのため api を先に宣言し、panic のレスポンスを書く関数からは、作ったあとの api を参照する。
	var api huma.API
	router.Use(middleware.AccessLog(logger))
	router.Use(middleware.Recover(logger, func(w http.ResponseWriter, r *http.Request) {
		writeError(api, w, r, http.StatusInternalServerError, "internal server error")
	}))
	api = humachi.New(router, APIConfig())
	router.NotFound(func(w http.ResponseWriter, r *http.Request) {
		writeError(api, w, r, http.StatusNotFound, "not found")
	})
	health.Register(api)
	return router
}

// writeError は、Huma のルートの外（panic、どのルートにも当たらないリクエスト）で起きたエラーを、
// Huma のルートと同じエラー形式（RFC 9457）で書く。対応する Operation はないので nil を渡す。
func writeError(api huma.API, w http.ResponseWriter, r *http.Request, status int, msg string) {
	_ = huma.WriteErr(api, humachi.NewContext(nil, r, w), status, msg)
}

// APIConfig は Huma の設定を返す。各リソースのテストでも humatest に渡し、本番と同じレスポンスを検査する。
func APIConfig() huma.Config {
	return huma.DefaultConfig(apiTitle, apiVersion)
}
