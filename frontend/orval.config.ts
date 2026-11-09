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
        runtime: "process.env.NEXT_PUBLIC_API_URL",
      },
      clean: true,
    },
  },
});
