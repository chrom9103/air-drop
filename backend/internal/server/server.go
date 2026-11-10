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
	"github.com/chrom9103/air-drop/backend/internal/problem"
)

const (
	apiTitle   = "AirDrop API"
	apiVersion = "1.0.0"
)

// New は、すべてのエンドポイントを登録した http.Handler を返す。
// アクセスログは chi の層に付け、どのルートにも当たらないリクエストも記録する。
// panic の受け止めはアクセスログの内側に付け、panic したリクエストも 500 として記録する。
func New(logger *slog.Logger) http.Handler {
	problem.SetLogger(logger)
	router := chi.NewRouter()
	router.Use(middleware.AccessLog(logger))
	router.Use(middleware.Recover(logger, func(w http.ResponseWriter, _ *http.Request) {
		problem.Write(w, problem.InternalError, "internal server error")
	}))
	api := humachi.New(router, APIConfig())
	RegisterAll(api)
	router.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		problem.Write(w, problem.NotFound, "not found")
	})
	return router
}

// RegisterAll は、Huma API にすべてのリソースのエンドポイントを登録する。
func RegisterAll(api huma.API) {
	health.Register(api)
}

// APIConfig は Huma の設定を返す。各リソースのテストでも humatest に渡し、本番と同じレスポンスを検査する。
func APIConfig() huma.Config {
	return huma.DefaultConfig(apiTitle, apiVersion)
}
