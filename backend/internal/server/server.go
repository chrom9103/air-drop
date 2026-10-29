// Package server は、ルーターを組み立て、各エンドポイントを登録する。
package server

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
)

const (
	apiTitle   = "AirDrop API"
	apiVersion = "1.0.0"
)

// New は、すべてのエンドポイントを登録した http.Handler を返す。
func New() http.Handler {
	router := chi.NewRouter()
	api := humachi.New(router, apiConfig())
	Register(api)
	return router
}

// apiConfig は Huma の設定を返す。テストでも同じ設定を使い、本番と同じレスポンスを検査する。
func apiConfig() huma.Config {
	return huma.DefaultConfig(apiTitle, apiVersion)
}

// Register は、api にエンドポイントを登録する。テストでは humatest の API を渡す。
func Register(api huma.API) {
	registerHealth(api)
}

type healthOutput struct {
	Body struct {
		Status string `json:"status" example:"ok" doc:"常に ok"`
	}
}

// registerHealth は、Cloud Run などが死活監視に使う GET /health を登録する。
// Cloud Run は z で終わるパスの一部を予約しているため、/healthz にしない。
func registerHealth(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get-health",
		Method:      http.MethodGet,
		Path:        "/health",
		Summary:     "死活監視",
		Tags:        []string{"health"},
	}, func(ctx context.Context, _ *struct{}) (*healthOutput, error) {
		out := &healthOutput{}
		out.Body.Status = "ok"
		return out, nil
	})
}
