// Package server は、ルーターと Huma の API を組み立て、各リソースのエンドポイントを登録する。
// エンドポイントの定義は持たない。リソースごとのパッケージ（internal/health など）が持つ。
package server

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"

	"github.com/chrom9103/air-drop/backend/internal/health"
)

const (
	apiTitle   = "AirDrop API"
	apiVersion = "1.0.0"
)

// New は、すべてのエンドポイントを登録した http.Handler を返す。
func New() http.Handler {
	router := chi.NewRouter()
	api := humachi.New(router, APIConfig())
	health.Register(api)
	return router
}

// APIConfig は Huma の設定を返す。各リソースのテストでも humatest に渡し、本番と同じレスポンスを検査する。
func APIConfig() huma.Config {
	return huma.DefaultConfig(apiTitle, apiVersion)
}
