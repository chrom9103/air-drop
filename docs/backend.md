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
3. **位置の確認**:
   - 誤差の上限、キャンパスの範囲、移動速度、`user_last_positions` の更新、25m＋誤差の判定（[db.md](./db.md#41-位置の確認共通go側)）。
   - しきい値は設定値にし、当面は仮の値（誤差50m）で作る。
   - `display_location`（ぼかした位置）を計算する。投稿ごとにランダムな方向と距離（0〜5m、仮の値で設定値にする）にずらす（[db.md](./db.md#46-ぼかした位置の計算go側)）。
4. **Storage**:
   - アップロード用・読み取り用の署名付きURLの発行と、ファイルの削除。画像をGo経由で返さない。
   - `/internal/storage-cleanup` で削除待ちのファイルを消す（GitHub Actionsから呼ぶ）。
5. **エラー・OpenAPI**:
   - エラーはRFC 9457形式＋ `code` で返す（[api/README.md](./api/README.md#32-レスポンスとエラー)）。
   - Huma の `ErrorDetail` と `errors` 配列はAPIレスポンスに含めない（[logging-and-errors.md](./logging-and-errors.md#32-backend-の-api-エラーレスポンス)）。
   - リポジトリ直下で `go -C backend run ./cmd/openapi` を実行してHumaから `backend/openapi.json` を出力し、Orvalでフロントの型とFetch関数を生成する。`go -C backend` が生成コマンドの作業ディレクトリを `backend/` に固定する。CIで生成差分を検査する。
6. **CORS・レート制限**:
   - CORSはフロントのURL（`*.workers.dev` のオリジン）だけ許可する。ワイルドカード（`*.workers.dev` 全体）は許可しない。利用者ごとに総リクエスト数の上限をかける。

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
| 内部APIの共有の秘密鍵（`INTERNAL_API_SECRET`） | `/internal/...` の認証 |
| CORSで許可するオリジン（`CORS_ALLOWED_ORIGINS`） | フロントの標準URL（`*.workers.dev`）とローカルのURL |
| 位置の確認のしきい値（`LOCATION_MAX_ACCURACY_M`・`LOCATION_MAX_SPEED_MPS`） | 誤差の上限（仮：50m）、移動速度の上限（仮：秒速10m） |

起動時に読み込むのは次の6つです（`DATABASE_URL` は BE-01、`SUPABASE_URL` は BE-04、位置の確認のしきい値は BE-08 で追加）。

| 環境変数 | 説明 | 省略時 |
| :--- | :--- | :--- |
| `PORT` | 待ち受けるポート。Cloud Runが指定する | `8080` |
| `LOG_LEVEL` | ログの最低レベル（`debug`・`info`・`warn`・`error`） | `info` |
| `DATABASE_URL` | DBの接続文字列。未設定ならエラーで起動しない。起動時に接続を確かめ、失敗したら起動を止める | 必須 |
| `SUPABASE_URL` | SupabaseのプロジェクトURL。`https://` で始まらなければエラーで起動しない。起動時にJWKSを取得し、失敗したら起動を止める | 必須 |
| `LOCATION_MAX_ACCURACY_M` | 位置の確認で受け付ける誤差の上限（m）。正の数でなければエラーで起動しない | `50`（仮。DEC-06で決める） |
| `LOCATION_MAX_SPEED_MPS` | 位置の確認で受け付ける移動速度の上限（m/s）。正の数でなければエラーで起動しない | `10`（仮。DEC-06で決める） |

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
