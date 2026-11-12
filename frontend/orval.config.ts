import { defineConfig } from "orval";

export default defineConfig({
  api: {
    input: {
      target: "../backend/openapi.json",
    },
    output: {
      mode: "tags-split",
      target: "src/lib/api/generated/api.ts",
      schemas: "src/lib/api/generated/models",
      client: "fetch",
      baseUrl: {
        // 開発用の既定値。本番ではビルド時に NEXT_PUBLIC_API_URL を設定する。
        runtime: 'process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080"',
      },
      clean: true,
      override: {
        // 生成した関数はこの共通処理を通す（Bearer の付与、応答の整形）。
        mutator: {
          path: "./src/lib/api/client.ts",
          name: "customFetch",
        },
      },
    },
  },
});
