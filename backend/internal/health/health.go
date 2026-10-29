// Package health は、死活監視のエンドポイントを提供する。
package health

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

// healthOutput の型名は、OpenAPI のスキーマ名（HealthOutputBody）になる。
// Huma はパッケージ名を含めずに型名からスキーマ名を作るので、リソース名を含めて重複を避ける。
type healthOutput struct {
	Body struct {
		Status string `json:"status" example:"ok" doc:"常に ok"`
	}
}

// Register は、Cloud Run などが死活監視に使う GET /health を api に登録する。
// Cloud Run は z で終わるパスの一部を予約しているため、/healthz にしない。
func Register(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get-health",
		Method:      http.MethodGet,
		Path:        "/health",
		Summary:     "死活監視",
		Tags:        []string{"health"},
	}, func(_ context.Context, _ *struct{}) (*healthOutput, error) {
		out := &healthOutput{}
		out.Body.Status = "ok"
		return out, nil
	})
}
