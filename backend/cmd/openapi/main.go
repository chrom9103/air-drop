// Command openapi は、Huma の API 定義から openapi.json を生成する。
// データベースや環境変数を必要とせず、backend ディレクトリで実行する。
package main

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"os"

	"github.com/chrom9103/air-drop/backend/internal/server"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	_, api := server.New(logger)

	spec, err := api.OpenAPI().MarshalJSON()
	if err != nil {
		fatal(fmt.Errorf("marshal OpenAPI: %w", err))
	}

	var formatted json.RawMessage
	if err := json.Unmarshal(spec, &formatted); err != nil {
		fatal(fmt.Errorf("validate OpenAPI JSON: %w", err))
	}

	output, err := json.MarshalIndent(formatted, "", "  ")
	if err != nil {
		fatal(fmt.Errorf("format OpenAPI JSON: %w", err))
	}
	output = append(output, '\n')

	if err := os.WriteFile("openapi.json", output, 0o644); err != nil {
		fatal(fmt.Errorf("write openapi.json: %w", err))
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
