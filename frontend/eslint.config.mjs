import { defineConfig, globalIgnores } from "eslint/config";
import eslintConfigPrettier from "eslint-config-prettier/flat";
import nextVitals from "eslint-config-next/core-web-vitals";
import nextTs from "eslint-config-next/typescript";

const eslintConfig = defineConfig([
  ...nextVitals,
  ...nextTs,
  eslintConfigPrettier,
  // Next.js の生成物を ESLint の対象から除外します。
  globalIgnores([
    // eslint-config-next の既定の除外対象です。
    ".next/**",
    "out/**",
    "build/**",
    "next-env.d.ts",
    ".open-next/**",
    ".wrangler/**",
    "cloudflare-env.d.ts",
    // Orval の生成物（npm run generate:api）。手で直さないので対象にしない。
    // リクエストボディの型に使う NonReadonly などのヘルパーが any を含むため。
    "src/lib/api/generated/**",
  ]),
]);

export default eslintConfig;
