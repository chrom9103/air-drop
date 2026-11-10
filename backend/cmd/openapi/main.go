// Command openapi は、Huma の API 定義から openapi.json を生成する。
// データベースや環境変数を必要とせず、リポジトリルートから go -C backend で実行する。
package main

import (
	"bytes"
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
