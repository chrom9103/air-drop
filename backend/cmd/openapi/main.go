// Command openapi は、Huma の API 定義から openapi.json を生成する。
// データベースや環境変数を必要とせず、リポジトリルートから go -C backend で実行する。
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"

	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"

	"github.com/chrom9103/air-drop/backend/internal/profile"
	"github.com/chrom9103/air-drop/backend/internal/server"
	"github.com/chrom9103/air-drop/backend/internal/storage"
)

func main() {
	router := chi.NewRouter()
	api := humachi.New(router, server.APIConfig())
	// OpenAPI の生成では DB も Storage も使わない
	server.RegisterAll(api, profile.NewStore(nil), storage.New(storage.Config{}))

	spec, err := api.OpenAPI().MarshalJSON()
	if err != nil {
		fatal(fmt.Errorf("marshal OpenAPI: %w", err))
	}

	var output bytes.Buffer
	if err := json.Indent(&output, spec, "", "  "); err != nil {
		fatal(fmt.Errorf("format OpenAPI JSON: %w", err))
	}
	if err := output.WriteByte('\n'); err != nil {
		fatal(fmt.Errorf("format OpenAPI JSON: %w", err))
	}

	const outputPath = "openapi.json"
	if err := os.WriteFile(outputPath, output.Bytes(), 0o644); err != nil {
		fatal(fmt.Errorf("write OpenAPI to %s: %w", outputPath, err))
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
