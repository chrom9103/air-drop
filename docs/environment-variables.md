# 環境変数とシークレット

AirDrop の環境変数の名前、使う場所、環境ごとの設定先をまとめます（OPS-05）。ローカル用の例はリポジトリ直下の [`.env.example`](../.env.example) にあります。各変数の意味は [backend.md](./backend.md#3-必要な環境変数backend) と [frontend.md](./frontend.md#4-必要な環境変数frontend) も参照してください。

> [!IMPORTANT]
> 値（キー、パスワード、接続文字列）は、コード・ドキュメント・ログ・コミットに書かないでください（[logging-and-errors.md](./logging-and-errors.md)）。ローカルの `.env` はコミットしません。

---

## 1. 環境と設定先

| 環境 | 接続する Supabase | backend の値 | frontend の値 |
| :--- | :--- | :--- | :--- |
| ローカル | 開発用 Supabase | `.env`（docker compose が読む） | `.env`（docker compose が読む） |
| 開発環境 | 開発用 Supabase | GitHub の Environment `development` → デプロイ時に Cloud Run の環境変数へ渡す（OPS-01） | GitHub の Environment `development` → ビルド時に渡す（OPS-02） |
| 本番環境 | 本番用 Supabase | GitHub の Environment `production` → デプロイ時に Cloud Run の環境変数へ渡す（OPS-06） | GitHub の Environment `production` → ビルド時に渡す（OPS-06） |

- 開発環境と本番環境の値は、GitHub Environments（`development`・`production`）で分けます。両方に**同じ名前**で登録し、ワークフローは `environment:` を切り替えるだけにします。
- 秘密の値は Secrets に、公開してよい値は Variables に登録します。
- Cloud Run に渡した値は、GCP プロジェクトを閲覧できる人には見えます。GCP プロジェクトの権限は必要な人だけに付けてください。
- `NEXT_PUBLIC_` で始まる値は、Next.js がビルド時にブラウザ向けのコードへ埋め込みます。そのため、Cloudflare の実行時の変数ではなく、ビルド時に渡します。値を変えたら、ビルドとデプロイをやり直します。

---

## 2. アプリの環境変数

### 2.1. Backend（Go、Cloud Run）

| 名前 | 種類 | 説明 | ローカル | 開発・本番 | 使い始めるタスク |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `PORT` | — | 待ち受けるポート | compose で `8080` に固定 | Cloud Run が指定する（登録しない） | S-06 |
| `LOG_LEVEL` | Variable | ログの最低レベル（`debug`・`info`・`warn`・`error`）。省略時 `info` | `debug` | `info` | S-06 |
| `DATABASE_URL` | **Secret** | DB の接続文字列。Supavisor（トランザクションモード、ポート `6543`）を使う | 開発用 Supabase | 環境ごとの Supabase | BE-01 |
| `SUPABASE_URL` | Variable | Supabase のプロジェクト URL。JWKS の取得、Storage・管理 API の呼び出しに使う | 開発用 Supabase | 環境ごとの Supabase | BE-04 |
| `SUPABASE_SERVICE_ROLE_KEY` | **Secret** | Supabase のサービス権限のキー。新しい形式の **secret key（`sb_secret_…`）** を入れる（従来の `service_role` の JWT は使わない）。Storage の署名付き URL、利用者の削除に使う | 開発用 Supabase | 環境ごとの Supabase | BE-10 |
| `INTERNAL_API_SECRET` | **Secret** | 内部 API（`/internal/...`）の共有の秘密鍵。`openssl rand -base64 32` などで作る | 任意の値 | 環境ごとに別の値 | API-11 |
| `CORS_ALLOWED_ORIGINS` | Variable | CORS で許可するフロントのオリジン | `http://localhost:3000` | 環境ごとのフロントの URL（`*.workers.dev`） | BE-05 |

位置の確認のしきい値（誤差の上限、移動速度）も設定値にしますが、値が未決のため、名前は BE-08 で決めます。地図の位置をずらす幅の上限（仮の値 5m）も設定値にし、名前は BE-09 で決めます。

### 2.2. Frontend（Next.js、Cloudflare）

すべてブラウザに渡る値なので、秘密の値は入れません。

| 名前 | 種類 | 説明 | ローカル | 開発・本番 | 使い始めるタスク |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `NEXT_PUBLIC_SUPABASE_URL` | Variable | Supabase のプロジェクト URL | 開発用 Supabase | 環境ごとの Supabase | FE-01 |
| `NEXT_PUBLIC_SUPABASE_PUBLISHABLE_KEY` | Variable | Supabase の公開キー（publishable key、`sb_publishable_…`） | 開発用 Supabase | 環境ごとの Supabase | FE-01 |
| `NEXT_PUBLIC_API_URL` | Variable | API（Go）の URL | `http://localhost:8080` | 環境ごとの Cloud Run の URL（`*.run.app`） | FE-05 以降 |
| `NEXT_PUBLIC_SITE_URL` | Variable | フロントの URL。OAuth の戻り先（`/auth/callback`）の組み立てに使う | `http://localhost:3000` | 環境ごとのフロントの URL（`*.workers.dev`） | FE-01 |

`NEXT_PUBLIC_SITE_URL` の `/auth/callback` は、その環境の Supabase の Auth（URL Configuration）の Redirect URLs にも登録します。ローカルの `http://localhost:3000/auth/callback` は、開発用 Supabase に登録します。

---

## 3. GitHub に登録するもの

Environment `development` と `production` の両方に、同じ名前で登録します。値はそれぞれの環境のものです。

### 3.1. Secrets

| 名前 | 使うワークフロー |
| :--- | :--- |
| `DATABASE_URL` | API のデプロイ（OPS-01） |
| `SUPABASE_SERVICE_ROLE_KEY` | API のデプロイ（OPS-01） |
| `INTERNAL_API_SECRET` | API のデプロイ（OPS-01）、定期実行の `/internal/storage-cleanup`（OPS-04） |
| `CLOUDFLARE_API_TOKEN` | フロントのデプロイ（OPS-02） |

### 3.2. Variables

| 名前 | 使うワークフロー | 説明 |
| :--- | :--- | :--- |
| `GCP_PROJECT_ID` | API のデプロイ（OPS-01） | GCP のプロジェクト ID |
| `GCP_REGION` | API のデプロイ（OPS-01） | Cloud Run と Artifact Registry のリージョン |
| `GCP_WORKLOAD_IDENTITY_PROVIDER` | API のデプロイ（OPS-01） | Workload Identity 連携のプロバイダーのリソース名 |
| `GCP_SERVICE_ACCOUNT` | API のデプロイ（OPS-01） | デプロイに使うサービスアカウントのメールアドレス |
| `CLOUDFLARE_ACCOUNT_ID` | フロントのデプロイ（OPS-02） | Cloudflare のアカウント ID |
| `LOG_LEVEL`・`SUPABASE_URL`・`CORS_ALLOWED_ORIGINS` | API のデプロイ（OPS-01） | 2.1 を参照 |
| `NEXT_PUBLIC_SUPABASE_URL`・`NEXT_PUBLIC_SUPABASE_PUBLISHABLE_KEY` | フロントのデプロイ（OPS-02）、Supabase の停止防止 ping（OPS-04） | 2.2 を参照 |
| `NEXT_PUBLIC_API_URL` | フロントのデプロイ（OPS-02）、定期実行の `/internal/storage-cleanup`（OPS-04） | 2.2 を参照 |
| `NEXT_PUBLIC_SITE_URL` | フロントのデプロイ（OPS-02） | 2.2 を参照 |

- Workload Identity 連携を使うので、GCP のサービスアカウントのキー（JSON）は登録しません。
- マイグレーションは開発用 Supabase のダッシュボードで手動で適用するので（[db.md](./db.md#5-マイグレーション)）、DB に書き込むためのワークフロー用の Secret はありません。
- 今のワークフロー（`backend.yaml`・`frontend.yaml`・`security.yaml`）は、Secrets も Variables も使いません。

---

## 4. 追加・変更するとき

1. `.env.example` に、説明とスタブ値（`hoge` など）を足す。
2. 本書の表と、[backend.md](./backend.md) か [frontend.md](./frontend.md) の表を更新する。
3. 開発・本番で使うものは、GitHub の Environment `development`・`production` に登録してから、ワークフローを変える。
4. docker compose で渡すものは、`docker-compose.yaml` の `environment` にも足す。
