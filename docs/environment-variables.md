# 環境変数とシークレット

AirDrop の環境変数の名前、使う場所、環境ごとの設定先をまとめます（OPS-05）。ローカル用の例はリポジトリ直下の [`.env.example`](../.env.example) にあります。各変数の意味は [backend.md](./backend.md#3-必要な環境変数backend) と [frontend.md](./frontend.md#4-必要な環境変数frontend) も参照してください。

> [!IMPORTANT]
> 値（キー、パスワード、接続文字列）は、コード・ドキュメント・ログ・コミットに書かないでください（[logging-and-errors.md](./logging-and-errors.md)）。ローカルの `.env` はコミットしません。

---

## 1. 環境と設定先

| 環境 | 接続する Supabase | backend の値 | frontend の値 |
| :--- | :--- | :--- | :--- |
| ローカル | 開発用 Supabase | `.env`（docker compose が読む） | `.env`（docker compose が読む） |
| 公開環境 | 開発用 Supabase | GitHub のリポジトリの Secrets・Variables → デプロイ時に Cloud Run の環境変数へ渡す（OPS-01） | GitHub のリポジトリの Secrets・Variables → ビルド時に渡す（OPS-02） |

- 開発環境と本番環境は分けません。Supabase・Cloud Run・Cloudflare はそれぞれ1つだけで、開発中も公開後も同じものを使います（[requirements.md](./requirements.md#61-主な決定の経緯)）。
- 値は GitHub のリポジトリの Secrets・Variables に1組だけ登録します。GitHub Environments は使いません。
- 秘密の値は Secrets に、公開してよい値は Variables に登録します。
- Cloud Run に渡した値は、GCP プロジェクトを閲覧できる人には見えます。GCP プロジェクトの権限は必要な人だけに付けてください。
- `NEXT_PUBLIC_` で始まる値は、Next.js がビルド時にブラウザ向けのコードへ埋め込みます。そのため、Cloudflare の実行時の変数ではなく、ビルド時に渡します。値を変えたら、ビルドとデプロイをやり直します。

---

## 2. アプリの環境変数

### 2.1. Backend（Go、Cloud Run）

| 名前 | 種類 | 説明 | ローカル | 公開環境 | 使い始めるタスク |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `PORT` | — | 待ち受けるポート | compose で `8080` に固定 | Cloud Run が指定する（登録しない） | S-06 |
| `LOG_LEVEL` | Variable | ログの最低レベル（`debug`・`info`・`warn`・`error`）。省略時 `info` | `debug` | `info` | S-06 |
| `DATABASE_URL` | **Secret** | DB の接続文字列。Supavisor（トランザクションモード、ポート `6543`）を使う。統合テスト（`go test`）も使う | 開発用 Supabase | 開発用 Supabase | BE-01 |
| `SUPABASE_URL` | Variable | Supabase のプロジェクト URL。JWKS の取得、Storage・管理 API の呼び出しに使う | 開発用 Supabase | 開発用 Supabase | BE-04 |
| `SUPABASE_SERVICE_ROLE_KEY` | **Secret** | Supabase のサービス権限のキー。新しい形式の **secret key（`sb_secret_…`）** を入れる（従来の `service_role` の JWT は使わない）。Storage の署名付き URL、利用者の削除に使う。`sb_secret_` で始まらなければ起動しない | 開発用 Supabase | 開発用 Supabase | BE-10 |
| `INTERNAL_API_SECRET` | **Secret** | 内部 API（`/internal/...`）の共有の秘密鍵。`openssl rand -base64 32` などで作る。空なら起動しない | 任意の値 | ローカルとは別の値 | BE-16 |
| `CORS_ALLOWED_ORIGINS` | Variable | CORS で許可するフロントのオリジン。複数あるときはカンマで区切る。スキームとホスト（とポート）だけを書き、末尾の `/`・パス・ワイルドカード（`*`）は書かない（書くと起動しない）。空ならどのオリジンも許可しない | `http://localhost:3000` | フロントの URL（`https://air-drop-frontend.<サブドメイン>.workers.dev`） | BE-05 |
| `RATE_LIMIT_PER_MINUTE` | Variable | 利用者ごとに1分あたりに受け付けるリクエスト数の上限。省略時 `60`（仮） | 省略 | 省略（値を決めたら登録） | BE-05 |
| `STORAGE_SIGNED_URL_TTL_SECONDS` | Variable | Storage の署名付き URL（アップロード用・読み取り用）の有効期限（秒）。省略時 `600`（仮） | 省略 | 省略（値を決めたら登録） | BE-10 |
| `LOCATION_MAX_ACCURACY_M` | Variable | 位置の確認で受け付ける誤差の上限（m）。省略時 `50`（仮） | 省略 | 省略（DEC-06 で決めたら登録） | BE-08 |
| `LOCATION_MAX_SPEED_MPS` | Variable | 位置の確認で受け付ける移動速度の上限（m/s）。省略時 `10`（仮） | 省略 | 省略（DEC-06 で決めたら登録） | BE-08 |
| `LOCATION_BLUR_RADIUS_M` | Variable | 地図に出す位置をずらす最大の距離（m）。省略時 `5`（仮）。10 を超えるとエラーで起動しない | 省略 | 省略（値を見直したら登録） | BE-09 |

署名付き URL の有効期限も値が未決のため（[api/README.md](./api/README.md#6-未決事項)）、当面はコードの省略時の値（仮）を使います。

利用者ごとのリクエスト数の上限も値が未決のため（[api/README.md](./api/README.md#6-未決事項)）、当面はコードの省略時の値（仮）を使います。

位置の確認のしきい値は値が未決のため、当面はコードの省略時の値（仮）を使います。DEC-06 で値が決まったら、コードの省略時の値を変えるか、Variables に登録します。地図の位置をずらす幅の上限（`LOCATION_BLUR_RADIUS_M`、仮の値 5m）も、当面はコードの省略時の値を使います。値を見直したら、コードの省略時の値を変えるか、Variables に登録します。

### 2.2. Frontend（Next.js、Cloudflare）

すべてブラウザに渡る値なので、秘密の値は入れません。

| 名前 | 種類 | 説明 | ローカル | 公開環境 | 使い始めるタスク |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `NEXT_PUBLIC_SUPABASE_URL` | Variable | Supabase のプロジェクト URL | 開発用 Supabase | 開発用 Supabase | FE-01 |
| `NEXT_PUBLIC_SUPABASE_PUBLISHABLE_KEY` | Variable | Supabase の公開キー（publishable key、`sb_publishable_…`） | 開発用 Supabase | 開発用 Supabase | FE-01 |
| `NEXT_PUBLIC_API_URL` | Variable | API（Go）の URL | `http://localhost:8080` | Cloud Run の URL（`*.run.app`） | FE-05 以降 |
| `NEXT_PUBLIC_SITE_URL` | Variable | フロントの URL。OAuth の戻り先（`/auth/callback`）の組み立てに使う | `http://localhost:3000` | フロントの URL（`*.workers.dev`） | FE-01 |

`NEXT_PUBLIC_SITE_URL` の `/auth/callback` は、開発用 Supabase の Auth（URL Configuration）の Redirect URLs にも登録します。ローカルの `http://localhost:3000/auth/callback` と、公開環境のフロントの URL の両方を登録します。

---

## 3. GitHub に登録するもの

リポジトリの Secrets・Variables（Settings → Secrets and variables → Actions の Repository）に登録します。Environment は使いません。

### 3.1. Secrets

| 名前 | 使うワークフロー |
| :--- | :--- |
| `DATABASE_URL` | Backend の CI の統合テスト（BE-07）、API のデプロイ（OPS-01） |
| `SUPABASE_SERVICE_ROLE_KEY` | API のデプロイ（OPS-01） |
| `INTERNAL_API_SECRET` | API のデプロイ（OPS-01）、定期実行の `/internal/storage-cleanup`（OPS-04） |
| `CLOUDFLARE_API_TOKEN` | フロントのデプロイ（OPS-02） |

### 3.2. Variables

| 名前 | 使うワークフロー | 説明 |
| :--- | :--- | :--- |
| `GCP_PROJECT_ID` | API のデプロイ（OPS-01） | GCP のプロジェクト ID |
| `GCP_REGION` | API のデプロイ（OPS-01） | Cloud Run と Artifact Registry のリージョン（`asia-northeast1`） |
| `GCP_WORKLOAD_IDENTITY_PROVIDER` | API のデプロイ（OPS-01） | Workload Identity 連携のプロバイダーのリソース名（`projects/<プロジェクト番号>/locations/global/workloadIdentityPools/github/providers/air-drop`） |
| `GCP_SERVICE_ACCOUNT` | API のデプロイ（OPS-01） | デプロイに使うサービスアカウントのメールアドレス（`github-deployer@<プロジェクトID>.iam.gserviceaccount.com`）。作り方は [backend.md](./backend.md#gcp-の準備) |
| `CLOUDFLARE_ACCOUNT_ID` | フロントのデプロイ（OPS-02） | Cloudflare のアカウント ID |
| `LOG_LEVEL`・`SUPABASE_URL`・`CORS_ALLOWED_ORIGINS`・`LOCATION_MAX_ACCURACY_M`・`LOCATION_MAX_SPEED_MPS`・`LOCATION_BLUR_RADIUS_M`・`RATE_LIMIT_PER_MINUTE` | API のデプロイ（OPS-01） | 2.1 を参照。位置の確認のしきい値、ぼかす幅、リクエスト数の上限は、省略時の値から変えるときだけ登録する|
| `NEXT_PUBLIC_SUPABASE_URL`・`NEXT_PUBLIC_SUPABASE_PUBLISHABLE_KEY` | フロントのデプロイ（OPS-02）、Supabase の停止防止 ping（OPS-04） | 2.2 を参照 |
| `NEXT_PUBLIC_API_URL` | フロントのデプロイ（OPS-02）、定期実行の `/internal/storage-cleanup`（OPS-04） | 2.2 を参照 |
| `NEXT_PUBLIC_SITE_URL` | フロントのデプロイ（OPS-02） | 2.2 を参照 |

- Workload Identity 連携を使うので、GCP のサービスアカウントのキー（JSON）は登録しません。
- マイグレーションは開発用 Supabase のダッシュボードで手動で適用するので（[db.md](./db.md#5-マイグレーション)）、DB に書き込むためのワークフロー用の Secret はありません。
- 今のワークフローで Secret を使うのは、`backend.yaml` の統合テスト（`DATABASE_URL`）、`frontend-deploy.yaml` のデプロイ（`CLOUDFLARE_API_TOKEN`）、`backend-deploy.yaml` のデプロイ（`DATABASE_URL`・`SUPABASE_SERVICE_ROLE_KEY`・`INTERNAL_API_SECRET`）、`scheduled.yaml` の定期実行（`INTERNAL_API_SECRET`）です。統合テスト・フロントのデプロイ・定期実行は、対応する Secret や Variable が空だと失敗します。
- `backend-deploy.yaml` は、空の Secret・Variable を Cloud Run に渡しません。`CORS_ALLOWED_ORIGINS` が未登録だと、デプロイはできますが、ブラウザ（フロント）から API を呼べません。`DATABASE_URL`・`SUPABASE_URL`・`SUPABASE_SERVICE_ROLE_KEY`・`INTERNAL_API_SECRET` が空だと、API が起動せずデプロイが失敗します。
- `frontend-deploy.yaml` は `NEXT_PUBLIC_` で始まる Variables をビルド時に渡します。未登録の値は空でビルドされます（`NEXT_PUBLIC_API_URL` が空のときは、ローカル用の既定値 `http://localhost:8080` になります）。

---

## 4. 追加・変更するとき

1. `.env.example` に、説明とスタブ値（`hoge` など）を足す。
2. 本書の表と、[backend.md](./backend.md) か [frontend.md](./frontend.md) の表を更新する。
3. 公開環境や CI で使うものは、GitHub のリポジトリの Secrets・Variables に登録してから、ワークフローを変える。
4. docker compose で渡すものは、`docker-compose.yaml` の `environment` にも足す。
