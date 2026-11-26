# AirDrop

## Build & Test
コミット前に、変更したディレクトリの検証をすべて実行し、パスすることを確認する。各ディレクトリの雛形（S-05、S-06、S-07）ができたら、実際のコマンドに合わせて本節を更新する。

- Frontend（`cd frontend`）: 型チェック `npm run typecheck`、Lint `npm run lint`、整形チェック `npm run format:check`、テスト `npm test`、ビルド `npm run build`（CI は `.github/workflows/frontend.yaml` で同じコマンドを実行する。main に入ると `.github/workflows/frontend-deploy.yaml` が Cloudflare Workers にデプロイする）
- Backend（`cd backend`）: `go vet ./...`、Lint `go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0 run`（設定は `backend/.golangci.yaml`）、`go test ./...`、`go build ./...`（CI は `.github/workflows/backend.yaml` で同じコマンドを実行する。main に入ると `.github/workflows/backend-deploy.yaml` が Cloud Run にデプロイする）
- APIの受け入れテスト（`cd backend`）: API-01〜11 の PR では、`DATABASE_URL` を環境変数に入れて、その子Issueに書かれた受け入れテスト（例: `go test -tags acceptance ./acceptance/ -run '^TestAPI04_(Get|GetAfterGone|GetMedia)$'`）を実行し、すべて通ることを確かめて結果を PR に書く。親の API タスクを閉じる前に `-run '^TestAPIxx_'`（xx はタスクID の番号）がすべて通ることを確かめる。CI では動かない（[`backend/acceptance/README.md`](backend/acceptance/README.md)）
- sqlc: SQL（`backend/queries/`）やスキーマを変えたら生成し直し、生成コードの差分もコミットする。
- OpenAPI: APIを変えたらリポジトリ直下で `go -C backend run ./cmd/openapi`、`frontend/` で `npm run generate:api` を実行し、`backend/openapi.json` と `frontend/src/lib/api/generated/` の差分を同じコミットに含める（CI は `.github/workflows/openapi.yaml` で生成差分を検査する）。
- 秘密情報の検出: CI（`.github/workflows/security.yaml`）で Gitleaks を実行する（設定は `.gitleaks.toml`）。手元では `docker run --rm -v "$PWD:/repo" zricethezav/gitleaks:v8.24.0 detect --source /repo --redact -v` で確認できる。
- 動作確認: `.env` を開発用Supabaseに向け、リポジトリ直下で `docker compose up --build` を実行し、backend・frontend を起動して行う（停止は `docker compose down`）。ローカルにはSupabaseを立てない。位置情報を使う画面は、HTTPSの開発環境とスマホの実機で確認する。

## Architecture
- `frontend/`: Next.js（App Router / TypeScript / Tailwind v4）。ブラウザからGoのAPIを直接呼ぶ。Next.jsのAPIルート（`/api/...`）は作らない。
- `backend/`: Go（chi ＋ Huma ＋ pgx ＋ sqlc）。Dropの中身と位置を扱い、権限チェックをすべて行う。WebSocketは持たない。
- `supabase/`: マイグレーション、シードのSQL（開発用Supabaseのダッシュボードで手動で適用する）。クライアントから読めるテーブルは `drop_markers`・`profiles`（自分の行）・`campus` だけ。
- API を変更するときは、生成したフロントの型（`frontend/src/lib/api/generated/`）を同じ PR に入れる。画面の実装は、対応する FE タスクで行ってよい。
- 要件定義書: `docs/`（索引は [`docs/README.md`](docs/README.md)。更新規約もここに書いてある）
- タスクとその依存: [`docs/development-plan.md`](docs/development-plan.md)

## Boundaries

### Always
- 応答・コメント・ドキュメント・コミットメッセージ・PR は日本語で書く。
- 仕様や挙動を述べる前に、一次情報（実装コード / 要件定義書 / 公式ドキュメント）を確認する。
- 確認できていないことは断定しない。仕様は「推定」、実行できなかった検証は「未実施」と明記する。
- 要件定義書・実装コード・ユーザー指示の間で矛盾がある場合は、独断せずユーザーに確認する。
- 要件定義書で「未決」「案」となっている値を、独断で確定させない。仮の値で実装するときは設定値にし、仮であることを PR に書く。
- 依頼範囲外の変更を混ぜない。無関係な問題を見つけたら、修正せず報告する。
- ブランチ名: `<ユーザー名>/<種別>-<内容>`（例: `chrom/fix-xxx`）
- コミット: `feat:` `fix:` `refactor:` `docs:` `test:` `add:` `delete:` のいずれかを先頭に付け、1コミット = 1つの論理的変更とする。
- PR: [`.github/pull_request_template.md`](.github/pull_request_template.md) を使う。開発計画のタスクIDがあれば、PR のタイトルと本文に書く。
- バグ修正・機能追加では、対応するテストを追加・更新する。
- 環境変数の仕様は `.env.example` で確認し、追加・変更時は同ファイルも更新する。

### Ask first
- 公開 API エンドポイントや DB スキーマの破壊的変更。
- RLS ポリシーの追加・変更、Realtime で配信するテーブルの追加。
- 新規の外部パッケージ（npm / Go モジュール）の追加。
- 共通基盤・認証ロジック・CI/CD ワークフローの権限設定の変更。
- 破壊的操作（削除処理、外部サービスへの書き込み等）の実行。

### Never
- `.env` の読み取り、および API キー・トークン・パスワード・Supabase のサービス権限のキーなどのハードコード。
- 利用者の位置・Dropの中身・ニックネーム・ハンドルネームなどの個人情報や、署名付きURLを、ログ・エラー・テストデータ・コミットに含めること。範囲と出力規約は [`docs/logging-and-errors.md`](docs/logging-and-errors.md) に従う。
- 投稿者のID（`author_id`）や正確な位置（`location`）を API のレスポンスに含めること。
- `drops` などをクライアント（supabase-js）から読めるようにすること。
- 作業ブランチ以外（特に `main`）への直接 push / merge、`force push`、`--no-verify` による hook 回避。
- テストを通すためだけの、テストの削除・スキップ・弱体化。
- デバッグ用の仮コードやログのコミット。
