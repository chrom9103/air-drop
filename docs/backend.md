# Backend 要件定義・アーキテクチャ (Go)

## 1. 概要
Go ＋ chi ＋ Huma を採用した、Dropの中身と位置を扱うバックエンドです（`backend/`）。Cloud Run（REST専用、最小インスタンス数0）で動かし、Cloud Runの標準URL（`*.run.app`）の `/v1` で公開します（独自ドメインは使いません）。
Dropの中身と正確な位置は、位置を検証したこのAPI経由でのみ返します。

> [!TIP]
> **API 仕様書・DB スキーマ**:
> - API エンドポイント詳細仕様: [docs/api/README.md](./api/README.md)
> - データベーススキーマ仕様: [docs/db.md](./db.md)

### ディレクトリ構成

```text
backend/
├─ cmd/api/      APIサーバーのエントリーポイント
├─ cmd/openapi/  OpenAPI仕様書の生成コマンド
├─ internal/     ハンドラー、認証、位置の確認など
└─ queries/      sqlc用のSQL
```

`internal/` のパッケージは、次のように分けます。

- `internal/server` は組み立てだけを行います（chiのルーター、ルーター全体のミドルウェア、Humaの設定、各リソースの登録）。エンドポイントは定義しません。
- ルーター全体に付けるミドルウェア（アクセスログ、panic の受け止めなど）は `internal/middleware` で定義し、`internal/server` で付けます。panic の受け止めはアクセスログの内側に付け、panic したリクエストも 500 として記録します。
- Huma のルートの外で起きたエラー（panic、どのルートにも当たらないリクエスト）も、`internal/server` で Huma と同じエラー形式（RFC 9457）にして返します。405 は、`Allow` ヘッダーを付けるため chi の既定のまま返します（chi は、独自の 405 のハンドラーには許可するメソッドを渡さない）。
- `internal/logging` はロガーの作成だけを行い、HTTPやchiには依存しません。
- エンドポイントはリソースごとのパッケージ（`internal/health`、`internal/drop` など）に置き、`Register(api huma.API)` で登録します。依存（DB、認証、ロガーなど）があるリソースは、依存を持つ構造体を作り、その `Register` メソッドで登録します。
- リソースのテストは、`testutil.NewAPI(t)`（中身は `humatest.New(t, server.APIConfig())`）で本番と同じHumaの設定を使います。
- DBを使うリソースは、`*pgxpool.Pool` ではなく `database.DB`（`sqlcgen.DBTX` ＋ `Begin`）を受け取ります。本番ではプールを、統合テストではトランザクションを渡します。
- Humaは型名からOpenAPIのスキーマ名を作り、パッケージ名を含めません。名前が重なると起動時に失敗するので、入出力の型名にはリソース名を含めます（例：`healthOutput`）。

AuthWebAppと共有する認証などの共通モジュールは、まず `backend/internal/` に作り、形が固まってから切り出します。

---

## 2. 主要責務

1. **DBアクセス**:
   - pgxの接続プールでSupabaseに接続する。Cloud RunからはSupavisor（トランザクションモード）を使うため、プリペアドステートメントのキャッシュを無効にする。
   - SQLはsqlcで生成する。`geography` 型は `ST_Y()`・`ST_X()` で緯度と経度に分けて取り出す。CIで生成漏れを検査する。
2. **認証・認可**:
   - SupabaseのJWKSでJWTの署名と有効期限を検証し、`sub` を利用者IDとして使う（lestrrat-go/jwx。AuthWebAppと同じ検証方式）。
   - `profiles` に行がなければ作成する。
   - サービス権限で接続しRLSを素通りするので、**権限チェックは必ずGo側で行う**（ガイドラインへの同意、ニックネーム、投稿停止、自分のDropか、管理者か）。
   - 部品（`internal/auth`、BE-04・API-01）：
     - ミドルウェアは、`auth.Authenticate`（トークンを確かめ、利用者IDを context に入れる。DB は使わない）→ レート制限 → `auth.Authorize`（`profiles` の行を用意して読み、認可の条件を確かめる）の順に付ける。上限を超えたリクエストは DB を使わずに断り、認可で断るリクエストも上限に数える。
     - `auth.Authorize` は、`profiles` の行を用意して読み（なければ作る。1回の問い合わせ）、行を context に入れる（`auth.UserID`・`auth.ProfileFrom`）。ハンドラーは自分の行を読み直さずに使える。
     - 認可の条件（[api/README.md](./api/README.md#認可レベル)）は、エンドポイントの登録時に `auth.Require(op, auth.Authenticated)` か `auth.Require(op, auth.Agreed)` で付ける。条件はビット（`auth.Requirement`）で、Poster と Active のような独立した条件は `|` で組み合わせる。Authenticated より上の条件には、`Require` が Agreed を足す。`Agreed` で未同意なら、リクエストボディを読む前に `403 guidelines_required` を返す。Poster・Active は、使うエンドポイント（API-03 など）で、`auth.Requirement` の定数と `rules`（条件の確かめ方と返す `code` の表）に1つずつ足す。`Require` は、認証と認可のミドルウェアが返しうるエラー（401・429、Authenticated より上の条件なら 403）を `op.Errors` に足し、OpenAPI の responses に載せる（Huma が 500 も足す）。エンドポイント固有のエラー（400 など）は、`Require` に渡す `op.Errors` に入れておく。
     - `profiles` の読み書きのエラーは `auth.ProfileError` でレスポンスにする（利用者がいなければ `401`、それ以外は `500`）。ミドルウェアとハンドラーの両方で使う。
     - ミドルウェアで `code` を区別したエラーを返すときは `problem.WriteHuma`、作り済みのエラー（`auth.ProfileError` など）を返すときは `problem.WriteHumaErr` を使う（`huma.WriteErr` はステータスから `code` を決めるため）。
   - 部品（`internal/profile`、API-01）：`profiles` の行の型（`profile.Profile`）と規則（O2 のタンクが満タンになるまでの時間 `profile.TankRefill`、`TankFullAt`）、DB の読み書き（`profile.Store`）を持つ。
     - `Store` のメソッドは、どれも `database.WithQueryTimeout`（5秒）で期限を付けて DB を呼ぶ（DB や pooler が応答しないときに、リクエストと接続が止まったままにならないように）。行がない（利用者が消えた）ときは `profile.ErrNotFound` を返す。
     - O2 を送るときの満タンかの確認（API-05 の SQL）にも、`profile.TankRefill` を渡して使い、規則を1か所にする。
   - 部品（`internal/jsonbody`、API-01）：ボディを Huma の検証に任せず、ハンドラーで読むエンドポイントを登録する（`jsonbody.Register`）。OpenAPI には JSON のリクエストボディを載せる。ボディを検証しないので、Huma が足す 422 は responses から消す。
   - `/v1/me`（`internal/me`、API-01）：
     - `PATCH /v1/me` は、ボディをそのまま受け取って読み、`nickname` がない・文字列でない・壊れた JSON・範囲外、ほかのキーがある（大文字小文字の違うキーや、重なったキーも含む）を、どれも `400 invalid_request` にする（Huma の検証に任せると、`code` のない 422 になるため）。登録は `jsonbody.Register` で行う。前後の空白は、フロントの検査（JavaScript の `trim`）と同じ文字を除き（`unicode.IsSpace` から U+0085 を外し、U+FEFF を足したもの）、文字数はコードポイントで数える。上限は 16 字（`me.NicknameMaxRunes`。`profiles` の check と同じ）。
     - `POST /v1/me/guidelines-agreement` は、仮で `GET /v1/me` と同じ形を 200 で返す（レスポンスは未定）。すでに同意していれば、最初に同意した時刻のままにする。
3. **位置の確認**:
   - 誤差の上限、キャンパスの範囲、移動速度、`user_last_positions` の更新、25m＋誤差の判定（[db.md](./db.md#41-位置の確認共通go側)）。
   - しきい値は設定値にし、当面は仮の値（誤差50m）で作る。
   - `display_location`（ぼかした位置）を計算する。投稿ごとにランダムな方向と距離（0〜5m、仮の値で設定値にする）にずらす（[db.md](./db.md#46-ぼかした位置の計算go側)）。
4. **Storage**:
   - アップロード用・読み取り用の署名付きURLの発行と、ファイルの削除。画像をGo経由で返さない。
   - 部品（`internal/storage`、BE-10）：Supabase Storage の REST API を、サービス権限のキー（`apikey` ヘッダー）で呼ぶ。外部のパッケージは使わない。
     - `SignUpload`（アップロード用）、`SignRead`・`SignReadMany`（読み取り用。1件・まとめて1回で）、`Delete`（ファイルの削除。1回に1000件ずつ送る）。バケットは `drops`。
     - 返す URL は `<SUPABASE_URL>/storage/v1/object/...` の絶対 URL で、期限（`STORAGE_SIGNED_URL_TTL_SECONDS`、仮：10分）を一緒に返す。アップロード用の URL は Supabase 側で期限が2時間に決まる（開発用 Supabase で確かめた。指定する方法は見つかっていない）ので、返す期限より長く使える。
     - `NewObjectPath` でパス（`<user_id>/<uuid>.<拡張子>`）を作り、`IsOwnedBy` で自分のフォルダのパスかを確かめる。
     - エラーには処理名と HTTP ステータスだけを含め、署名付き URL・パス（利用者 ID を含む）・キー・Storage の応答本文は含めない。`SignedURL` は文字列にしたりログに渡したりしても URL を出さない。
   - `/internal/storage-cleanup` で削除待ちのファイルを消す（GitHub Actionsから呼ぶ）。
5. **エラー・OpenAPI**:
   - エラーはRFC 9457形式＋ `code` で返す（[api/README.md](./api/README.md#32-レスポンスとエラー)）。
   - Huma の `ErrorDetail` と `errors` 配列はAPIレスポンスに含めない（[logging-and-errors.md](./logging-and-errors.md#32-backend-の-api-エラーレスポンス)）。
   - リポジトリ直下で `go -C backend run ./cmd/openapi` を実行してHumaから `backend/openapi.json` を出力し、Orvalでフロントの型とFetch関数を生成する。`go -C backend` が生成コマンドの作業ディレクトリを `backend/` に固定する。CIで生成差分を検査する。
6. **CORS・レート制限**:
   - CORSはフロントのURL（`*.workers.dev` のオリジン）だけ許可する。ワイルドカード（`*.workers.dev` 全体）は許可しない。利用者ごとに総リクエスト数の上限をかける。
   - CORS（`internal/middleware/cors.go`、go-chi/cors）：`CORS_ALLOWED_ORIGINS` のオリジンと完全一致したものだけ許可する。メソッドは `GET`・`POST`・`PATCH`・`DELETE`、ヘッダーは `Authorization`・`Content-Type`。認証は Cookie を使わないので、credentials は許可しない。`Retry-After` をフロントから読めるようにする。プリフライトの結果は 600 秒キャッシュさせる。
   - レート制限（`internal/ratelimit`、go-chi/httprate）：認証済みの利用者ごとに、1分あたり `RATE_LIMIT_PER_MINUTE` 回（仮：60回）まで受け付け、超えたら `429 rate_limited` と `Retry-After` を返す。認証のない操作（`/health`）と、401 で断ったリクエストは数えない。カウンターはインスタンスのメモリにあるので、Cloud Run のインスタンスごとに数える（最大 2 インスタンスなので、実際の上限は最大で 2 倍）。

### 守るべき決まり
- **WebSocketを持たない**。リアルタイムはすべてSupabase Realtimeに任せる。
- **投稿者のIDと正確な位置をレスポンスに含めない**。
- ロガーは個人情報を出さない（[logging-and-errors.md](./logging-and-errors.md)）。
- 各エンドポイントのPRには、統合テストとフロント用の型の再生成を含める。

---

## 3. 必要な環境変数（Backend）

環境変数の名前は次のとおりです（OPS-05）。環境ごとの設定先と GitHub に登録するものは [environment-variables.md](./environment-variables.md)、ローカル用の例はリポジトリ直下の `.env.example` にあります。

| 設定 | 説明 |
| :--- | :--- |
| DBの接続文字列（`DATABASE_URL`） | Supavisor（トランザクションモード）経由 |
| SupabaseのプロジェクトURL（`SUPABASE_URL`） | JWKSの取得、Storage・管理APIの呼び出し |
| Supabaseのサービス権限のキー（`SUPABASE_SERVICE_ROLE_KEY`） | 新しい形式のsecret key（`sb_secret_…`）を入れる。Storageの署名付きURL、利用者の削除 |
| 署名付きURLの有効期限（`STORAGE_SIGNED_URL_TTL_SECONDS`） | アップロード用・読み取り用（仮：10分） |
| 内部APIの共有の秘密鍵（`INTERNAL_API_SECRET`） | `/internal/...` の認証 |
| CORSで許可するオリジン（`CORS_ALLOWED_ORIGINS`） | フロントの標準URL（`*.workers.dev`）とローカルのURL |
| 位置の確認のしきい値（`LOCATION_MAX_ACCURACY_M`・`LOCATION_MAX_SPEED_MPS`） | 誤差の上限（仮：50m）、移動速度の上限（仮：秒速10m） |
| 利用者ごとのリクエスト数の上限（`RATE_LIMIT_PER_MINUTE`） | 1分あたりの回数（仮：60回） |

起動時に読み込むのは次の10です（`DATABASE_URL` は BE-01、`SUPABASE_URL` は BE-04、位置の確認のしきい値は BE-08、CORS とリクエスト数の上限は BE-05、サービス権限のキーと署名付きURLの期限は BE-10 で追加）。

| 環境変数 | 説明 | 省略時 |
| :--- | :--- | :--- |
| `PORT` | 待ち受けるポート。Cloud Runが指定する | `8080` |
| `LOG_LEVEL` | ログの最低レベル（`debug`・`info`・`warn`・`error`） | `info` |
| `DATABASE_URL` | DBの接続文字列。未設定ならエラーで起動しない。起動時に接続を確かめ、失敗したら起動を止める | 必須 |
| `SUPABASE_URL` | SupabaseのプロジェクトURL。`https://` で始まらなければエラーで起動しない。起動時にJWKSを取得し、失敗したら起動を止める | 必須 |
| `SUPABASE_SERVICE_ROLE_KEY` | Supabaseのサービス権限のキー。新しい形式のsecret keyでなければ（`sb_secret_` で始まらなければ）エラーで起動しない | 必須 |
| `STORAGE_SIGNED_URL_TTL_SECONDS` | Storageの署名付きURLの有効期限（秒）。正の整数でなければエラーで起動しない | `600`（仮。[api/README.md](./api/README.md#6-未決事項) の未決） |
| `LOCATION_MAX_ACCURACY_M` | 位置の確認で受け付ける誤差の上限（m）。正の数でなければエラーで起動しない | `50`（仮。DEC-06で決める） |
| `LOCATION_MAX_SPEED_MPS` | 位置の確認で受け付ける移動速度の上限（m/s）。正の数でなければエラーで起動しない | `10`（仮。DEC-06で決める） |
| `CORS_ALLOWED_ORIGINS` | CORSで許可するオリジン（カンマ区切り）。`http`・`https` のスキームとホスト（とポート）だけでできていなければ、エラーで起動しない（ワイルドカード、パス、末尾の `/` は不可） | 空（どのオリジンも許可しない） |
| `RATE_LIMIT_PER_MINUTE` | 利用者ごとに1分あたりに受け付けるリクエスト数の上限。正の整数でなければエラーで起動しない | `60`（仮。[api/README.md](./api/README.md#6-未決事項) の未決） |

---

## 4. 開発・検証コマンド

Goは1.27.3を使います（`go.mod` で指定）。手元のGoが古くても、`GOTOOLCHAIN=auto`（既定）なら必要な版が自動でダウンロードされます。コマンドは `backend/` で実行します。

| 目的 | コマンド |
| :--- | :--- |
| 起動 | `go run ./cmd/api`（死活監視は `GET /health`）。frontend とまとめて起動するときは、リポジトリ直下で `docker compose up --build`（README参照） |
| 静的検査 | `go vet ./...` |
| テスト | `go test ./...` |
| ビルド | `go build ./...` |
| コンテナのビルド | `docker build -t airdrop-api .` |
| sqlcの生成 | リポジトリ直下で `docker run --rm -v "${PWD}:/src" -w /src/backend sqlc/sqlc:1.30.0 generate`（CIは `.github/workflows/sqlc.yaml`） |

CI（`.github/workflows/backend.yaml`）でも、`backend/` かワークフロー自身を変えたPRとmainへのpushで、`go vet`、テスト、ビルドを行います。Goの版は `go.mod` から読みます。

### 統合テスト

DBを使うテストは、開発用Supabase（`DATABASE_URL`）に接続します（BE-07）。部品は `internal/testutil` にあります。

- `testutil.NewTx(t)` でトランザクションを張り、テストが終わったら必ずロールバックします。開発用Supabaseは開発者と共有していて、`drop_markers` はRealtimeで配信されるため、テストのデータはコミットしません。
- テスト用の利用者は、同じトランザクションの中で `auth.users` に行を足して作ります（`testutil.CreateUser` は `profiles` も作り、`testutil.CreateAuthUser` は `auth.users` だけを作る）。メールアドレスなどの個人情報は入れません。
- トランザクションの中では `now()` が変わりません。時刻を使う判定（移動速度、O2の7日上限など）は、SQLの `now()` に頼らず、Goから時刻を引数で渡して確かめられるようにします。
- `DATABASE_URL` がなければ、手元では統合テストを飛ばします（`t.Skip`）。CI（`CI=true`）では失敗させます。CIはリポジトリの Secret `DATABASE_URL` を読みます。
- 手元で統合テストを流すときは、`DATABASE_URL` を環境変数に入れて `go test ./...` を実行します。開発用Supabaseに最新のマイグレーションが当たっていないと失敗します。

### APIの受け入れテスト

API-01〜11 の受け入れテストは `backend/acceptance/` にあります（ビルドタグ `acceptance`。普段の `go test ./...` と CI では動きません）。各 API の PR は、そのタスク ID の受け入れテストがすべて通ることを完了条件にします。

- 実行：`DATABASE_URL` を環境変数に入れて、`go test -tags acceptance ./acceptance/ -run '^TestAPI04_'` のようにタスク ID で選びます。
- サーバー全体をプロセスの中で組み立て（`buildHandler`）、`httptest` で呼びます。DB は統合テストと同じくロールバックするトランザクション、JWT は `testutil.NewIssuer`、Storage と Auth の管理 API は偽の Supabase です。
- 前提のデータは DB に直接作るので、テストする API 以外の API ができていなくても流せます。
- 詳しくは [backend/acceptance/README.md](../backend/acceptance/README.md) を見てください。

### テスト用のJWT

認証が要るエンドポイントのテストでは、本物のSupabaseからJWTを取らず、`testutil.NewIssuer(t)` で発行します（BE-07）。

- テストの中でES256の鍵のペアを作り、その公開鍵を `httptest` のサーバーで JWKS として配ります（`<SupabaseURL()>/auth/v1/.well-known/jwks.json`。Supabaseと同じパス）。検証する側（BE-04）には、`SUPABASE_URL` の代わりに `SupabaseURL()` を渡します。
- `Bearer(t, sub)` で `Authorization` ヘッダーの値を作ります。クレームは Supabase のアクセストークンに合わせ、`sub`・`iss`（`<SUPABASE_URL>/auth/v1`）・`aud`（`authenticated`）・`role`（`authenticated`）・`iat`・`exp`（1時間後）を入れます。
- 期限切れや `aud` 違いなどは、`DefaultClaims(sub)` の値を書き換えて `Token(t, claims)` で作ります。空の文字列やゼロ値の時刻にしたクレームは、トークンに含めません。署名が違うトークンは、別の `NewIssuer` で作ります。

ログは標準出力にJSONで出します。Cloud Loggingが読めるように、レベルは `severity`、本文は `message` というキーにします。アクセスログには、メソッド、ルートのパターン（`/v1/drops/{id}` の形）、ステータス、所要時間だけを出します（ロガーは `internal/logging`、アクセスログは `internal/middleware`）。

---

## 5. デプロイ（Cloud Run）

API は Cloud Run に1つだけ置きます（OPS-01）。開発と本番は分けません。

- `backend/` かデプロイのワークフロー自身を変えたコミットが main に入ると、`.github/workflows/backend-deploy.yaml` が動きます。イメージをビルドして Artifact Registry に push し、Cloud Run にデプロイします。手動では Actions の `workflow_dispatch` から実行できます（main のときだけ。Workload Identity の条件で main 以外は断られます）。
- GCP への認証には Workload Identity 連携を使います。サービスアカウントのキー（JSON）は作りません。
- 環境変数は GitHub の Secrets・Variables から、デプロイのたびに Cloud Run に渡します（[environment-variables.md](./environment-variables.md)）。ワークフローにない環境変数は Cloud Run から消えるので、ダッシュボードで直接足さないでください。
- 公開の URL は `https://airdrop-api-….asia-northeast1.run.app` の形です。ワークフローの最後のステップ（Show service URL）に表示されます。

| 項目 | 値 |
| :--- | :--- |
| リージョン | `asia-northeast1`（開発用 Supabase と同じ東京） |
| Artifact Registry のリポジトリ | `airdrop`（Docker） |
| Cloud Run のサービス | `airdrop-api` |
| デプロイ用のサービスアカウント | `github-deployer`（`roles/run.admin`、リポジトリ `airdrop` への `roles/artifactregistry.writer`、実行用への `roles/iam.serviceAccountUser`） |
| 実行用のサービスアカウント | `airdrop-api-runtime`（ロールなし。GCP の API を呼ばないため） |
| インスタンス数 | 最小 0、最大 2（最大は無料枠を超えないための仮の値。ワークフローの `MAX_INSTANCES`） |
| アクセス | 未認証の呼び出しを許可する（ブラウザから直接呼ぶため。認証は API が JWT で行う） |

### GCP の準備

最初に1回だけ、GCP のプロジェクトのオーナーが Cloud Shell で実行します。`<プロジェクトID>` は置き換えてください。

```sh
PROJECT_ID=<プロジェクトID>
REGION=asia-northeast1
PROJECT_NUMBER=$(gcloud projects describe "$PROJECT_ID" --format='value(projectNumber)')
# GitHub のリポジトリ chrom9103/air-drop の数値の ID（名前と違い、作り直しても他人に使われない）
REPO_ID=1429600508
DEPLOYER="github-deployer@${PROJECT_ID}.iam.gserviceaccount.com"
RUNTIME="airdrop-api-runtime@${PROJECT_ID}.iam.gserviceaccount.com"

# 1. API を有効にする
gcloud services enable run.googleapis.com artifactregistry.googleapis.com \
  iam.googleapis.com iamcredentials.googleapis.com sts.googleapis.com --project "$PROJECT_ID"

# 2. イメージを置くリポジトリを作る
gcloud artifacts repositories create airdrop --repository-format=docker \
  --location "$REGION" --project "$PROJECT_ID"

# 3. サービスアカウントを作る
gcloud iam service-accounts create github-deployer --project "$PROJECT_ID"
gcloud iam service-accounts create airdrop-api-runtime --project "$PROJECT_ID"

# 4. デプロイ用に権限を付ける
gcloud projects add-iam-policy-binding "$PROJECT_ID" \
  --member "serviceAccount:${DEPLOYER}" --role roles/run.admin
gcloud artifacts repositories add-iam-policy-binding airdrop \
  --location "$REGION" --project "$PROJECT_ID" \
  --member "serviceAccount:${DEPLOYER}" --role roles/artifactregistry.writer
gcloud iam service-accounts add-iam-policy-binding "$RUNTIME" --project "$PROJECT_ID" \
  --member "serviceAccount:${DEPLOYER}" --role roles/iam.serviceAccountUser

# 5. Workload Identity のプールと、GitHub のプロバイダーを作る（このリポジトリの main だけ通す）
gcloud iam workload-identity-pools create github --location global --project "$PROJECT_ID"
gcloud iam workload-identity-pools providers create-oidc air-drop \
  --location global --workload-identity-pool github --project "$PROJECT_ID" \
  --issuer-uri "https://token.actions.githubusercontent.com" \
  --attribute-mapping "google.subject=assertion.sub,attribute.repository_id=assertion.repository_id,attribute.ref=assertion.ref" \
  --attribute-condition "assertion.repository_id == '${REPO_ID}' && assertion.ref == 'refs/heads/main'"

# 6. GitHub Actions からデプロイ用のサービスアカウントを使えるようにする
gcloud iam service-accounts add-iam-policy-binding "$DEPLOYER" --project "$PROJECT_ID" \
  --role roles/iam.workloadIdentityUser \
  --member "principalSet://iam.googleapis.com/projects/${PROJECT_NUMBER}/locations/global/workloadIdentityPools/github/attribute.repository_id/${REPO_ID}"

# GitHub の Variables に登録する値
echo "GCP_WORKLOAD_IDENTITY_PROVIDER=projects/${PROJECT_NUMBER}/locations/global/workloadIdentityPools/github/providers/air-drop"
echo "GCP_SERVICE_ACCOUNT=${DEPLOYER}"
```

続けて、GitHub の Variables・Secrets を登録します（[environment-variables.md](./environment-variables.md#3-github-に登録するもの)）。
