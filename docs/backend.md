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
- パッケージは、URL ではなく**扱うデータと依存**で分けます。
  - `internal/drop`：利用者が Drop を扱うものすべて（置く・拾う・読む・O2・通報・削除）。`/v1/me/drops`・`/v1/me/catches` も Drop の一覧なので、ここに置きます。
  - `internal/admin`：管理者の操作（`/v1/admin/...`、API-09）。
  - `internal/me`：`/v1/me` のうち `profiles` だけを扱うもの（状態・同意・ニックネーム）。
  - 依存が違うものは分けます（アカウント削除は `internal/account`、ファイル掃除は `internal/cleanup`、アップロードは `internal/upload`）。
- パッケージの中は、**タスクごとに1ファイル**にします（`internal/drop` なら `place.go`（API-03）、`read.go`（API-04）、`o2.go`（API-05）、`mine.go`（API-06）、`catches.go`（API-07）、`report.go`（API-08）。一覧はパッケージの説明にあります）。
  - 依存を持つ構造体と `Register` は `drop.go` などパッケージ名のファイルに置き、`Register` は各ファイルの `registerXxx` を呼ぶだけにします。骨組みのタスク（API-xx-0）は、ここに1行足します。
  - 複数のタスクで使う部分は、役割の名前のファイルに置きます（例：レスポンスを作る `view.go`）。
  - テストもファイルと同じ名前にし（`read.go` → `read_test.go`）、パッケージの中で共通の道具は `fixtures_test.go` に置きます。
  - SQL（`backend/queries/`）も同じ単位で分けます（`drop_read.sql`、`drop_place.sql` など）。sqlc はファイルごとに生成するので、並行して作業しても生成コードがぶつかりにくくなります。
- 複数のエンドポイントで繰り返す手順は、共通の部品を使います。
  - トランザクション：`database.InTx(ctx, db, timeout, fn)`。Begin・期限・ロールバック・コミットをまとめ、`fn` がエラーを返せばロールバックします（位置の確認で記録した位置も取り消される）。
  - エラー：ハンドラーは、返すエラーを `problem.OrInternal(err)` に通します。404・422 などのレスポンスのエラーはそのまま、DB・Storage の失敗は原因を付けた 500 になります。
  - sqlc の引数の UUID：`database.UUID(id)`。
- 依存は `server.Deps`（`internal/server`）にまとめて、`server.New(logger, verifier, deps, opts)` と `server.RegisterAll(api, deps)` に渡します（BE-11）。持っているのは、DB（`database.DB`）、`profiles` の読み書き（`server.Profiles`）、Storage（`server.Storage`）、位置の確認（`*location.Checker`）です。
  - エンドポイントが新しい依存を使うときは、`server.Deps` にフィールドを足して `Deps.Validate` に確認を足し、`cmd/api/main.go` と受け入れテストの `buildHandler`（`acceptance/harness_test.go`）で値を渡します。`Validate` の直し忘れは `TestDeps_ValidateChecksEveryField` が見つけます。
  - `cmd/api` と `buildHandler` は、`server.New` の前に `deps.Validate()` を呼びます。依存の渡し忘れは、そのエンドポイントを呼んだときに初めて 500 になり、`/health` では気づけないため、起動時（受け入れテストでは開始時）に止めます。`server.New` は確かめないので、`internal/server` のテストは使う依存だけを渡せばよいです。
  - 今ある依存の別の操作（Storage の読み取り用の URL など）を使うときは、フィールドを足さずに、`server.Profiles`・`server.Storage` のインターフェースにメソッドを足します。
  - エンドポイントの登録では依存を呼ばないので、OpenAPI の生成（`cmd/openapi`）では空の `server.Deps{}` を渡します。
- Huma の設定（`apiconfig.Config`）と、Huma のミドルウェアを付ける順番（`apiconfig.UseMiddleware`）は `internal/apiconfig` にあり、本番（`server.New`）とテスト（`internal/testutil`）が同じものを使います。`internal/server` はすべてのリソースのパッケージを import するので、リソースのパッケージのテストからは import できないためです。
- リソースのテストは、`testutil.NewAPI(t)`（設定だけ）か `testutil.NewHandlerAPI(t, profiles)`（設定と認証・認可のミドルウェア）で、本番と同じ組み立てを使います（[ハンドラーのテスト](#ハンドラーのテスト)）。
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
   - ミドルウェアは、`problem.Middleware`（エラーの書き出し。§5）→ `auth.AuthenticateInternal`（内部 API の秘密鍵。下）→ `auth.Authenticate`（トークンを確かめ、利用者IDを context に入れる。DB は使わない）→ レート制限 → `auth.Authorize`（`profiles` の行を用意して読み、認可の条件を確かめる）の順に付ける（`apiconfig.UseMiddleware`）。上限を超えたリクエストは DB を使わずに断り、認可で断るリクエストも上限に数える。
   - 内部 API（`/internal/...`、API-11）は、利用者の JWT ではなく共有の秘密鍵（`INTERNAL_API_SECRET`）の Bearer で認証する（BE-16）。登録時に `auth.RequireInternal(op)` を付ける。`RequireInternal` は操作を `Hidden` にして OpenAPI から外し、Security を外し（JWT を受け付けず、`auth.Authenticate`・レート制限・`auth.Authorize` は素通りする）、401 を `op.Errors` に足す。`auth.AuthenticateInternal` は、印のある操作か、パスが `/internal/` で始まる操作（付け忘れても素通りさせない）だけ確かめ、Bearer を SHA-256 にしてから `crypto/subtle` で秘密鍵と比べる（時間から中身も長さも分からない）。一致しなければ 401 `unauthorized`。秘密鍵と受け取った値は、ログにもエラーにも出さない。ハンドラーのテストでは `testutil.InternalBearer()` を送る。
   - 認可の条件（[api/README.md](./api/README.md#認可レベル)）は、エンドポイントの登録時に `auth.Require(op, auth.Authenticated)` や `auth.Require(op, auth.Agreed)` で付ける。`Require` は Security（bearer）と、ミドルウェアが返しうるエラー（401・429、条件があれば 403）を `op.Errors` に足し、OpenAPI に載せる。管理者だけが使う操作（`/v1/admin/...`、API-09）は `auth.Require(op, auth.Admin)` で付ける。`auth.Authorize` は同意を確かめた後に `profiles.role` が `admin`（`profile.Profile.IsAdmin`）かを確かめ、そうでなければ 403 `forbidden` にする。未同意の利用者は、管理者かどうかにかかわらず 403 `guidelines_required` になる（BE-14）。Drop を置く操作（`POST /v1/drops`、API-03）は `auth.Require(op, auth.Agreed|auth.Poster)` で付ける。`auth.Authorize` は同意を確かめた後にニックネームが設定済み（`profile.Profile.Nickname` が nil でない）かを確かめ、そうでなければ 403 `nickname_required` にする。Active（投稿停止中でない）は第2段階で、使うエンドポイントの PR で `auth.Requirement` に足す。Authenticated 以外の条件は、どれもガイドラインへの同意を前提にする（`auth.Authorize` は、Authenticated 以外なら同意を確かめる）。Security は直接書かず `Require` で付ける。付け忘れて Security だけを書いた操作は、同意の確認を飛ばさないよう `auth.Agreed` として扱う（403 は `op.Errors` に入らない）。
   - `auth.Authorize` は、読んだ `profiles` の行を context に入れる。ハンドラーは `auth.CurrentProfile` で取り出し、自分の行を読み直さない。利用者が消えていれば（トークンの確認の後に削除された）401、それ以外の失敗は 500（クライアントの切断は §5 の仕組みで 499 になる）。
   - `profiles` の型と読み書きは `internal/profile` に置く（`profile.Profile`、`profile.Store`）。`Store` は DB の呼び出しごとに `profile.QueryTimeout`（5秒）の期限を付け、利用者がいなければ `profile.ErrNotFound` を返す。
   - ハンドラーで `profiles` の書き換え（`profile.Store`）が失敗したら、`auth.ProfileError(err)` でレスポンスにする（利用者がいなければ 401、それ以外は 500。ミドルウェアと同じ対応）。
   - `/v1/me`（`internal/me`、API-01）：`GET` は `auth.CurrentProfile` の行から状態を作り、DB を読み直さない。O2 のタンクは `profile.TankRefill`（1時間）で満タンになるとして計算する。`PATCH` のボディの形の誤りは Huma の検証が 400 にし、ハンドラーは前後の空白を除いた文字数（コードポイントで1〜16字、`me.NicknameMaxRunes`）と U+0000（DB に保存できない）を確かめる。除く空白はフロントの検査（JavaScript の `trim`）と揃える（`unicode.IsSpace` から U+0085 を外し、U+FEFF を足したもの）。`POST /v1/me/guidelines-agreement` は、仮で `GET /v1/me` と同じ形を 200 で返す（レスポンスは未定）。
   - `DELETE /v1/me`（`internal/account`、API-10）：アカウント削除だけは、`profiles` ではなく Supabase Auth の管理 API を使うので、`internal/me` と分ける。`server.Deps.AuthAdmin`（本番は `authadmin.Client`）の `DeleteUser` で `auth.users` の行を消すと、`profiles` → `drops` などが連鎖で消え、画像・音声のパスは `drops` の削除のトリガー（`drops_enqueue_cleanup`、DB-09）が `storage_cleanup` に入れる（Storage は呼ばない）。`deleteMe`（API-10-1）は DB のトランザクションを使わず、自分の利用者 ID で `DeleteUser` を呼ぶだけ。成功は 204 No Content、`authadmin.ErrUserNotFound` は 404 `not_found`、それ以外の失敗は 500。ガイドラインに未同意の利用者も退会できるよう、`auth.Require(op, auth.Authenticated)` で登録している（403 は返さない）。Drop に付けなかったファイルは残る（uploads.md の未決事項）。
   - ミドルウェアで、ステータスだけでは決まらない `code`（403 の `guidelines_required` など）を返すときは `problem.WriteHuma` を使う（`huma.WriteErr` はステータスから `code` を決めるため）。
   - Supabase Auth の管理 API の部品（`internal/authadmin`、BE-15）：アカウント削除（`DELETE /v1/me`、API-10）で使う。`DeleteUser` は、サービス権限のキー（`apikey` ヘッダー。Storage と同じ）で `DELETE /auth/v1/admin/users/{id}` を呼び、`auth.users` の行を消す（連鎖削除でその人のデータが消える）。利用者がいなければ（404）`authadmin.ErrUserNotFound` を返し、どう扱うかは呼ぶ側が決める。それ以外の失敗は `authadmin.StatusError`（処理名と HTTP ステータス）。URL は利用者 ID を含むので、エラーには URL・利用者 ID・キー・応答本文を含めない。外部のパッケージは使わない。Auth の管理 API が `apikey` だけで通るかは、開発用 Supabase では未確認（推定）。`server.Deps` への配線は、使うエンドポイントを作る API-10 で行う。
3. **位置の確認**:
   - 誤差の上限、キャンパスの範囲、移動速度、`user_last_positions` の更新、25m＋誤差の判定（[db.md](./db.md#41-位置の確認共通go側)）。
   - しきい値は設定値にし、当面は仮の値（誤差50m）で作る。
   - `display_location`（ぼかした位置）を計算する。投稿ごとにランダムな方向と距離（0〜5m、仮の値で設定値 `LOCATION_BLUR_RADIUS_M` にする）にずらす（[db.md](./db.md#46-ぼかした位置の計算go側)）。部品は `location.Blurrer`（BE-09）。投稿のハンドラー（`internal/drop` の `place.go`、API-03）で、位置の確認を通った後に `Blur` を1回呼び、結果を `drops.display_location` に保存する。
4. **Storage**:
   - アップロード用・読み取り用の署名付きURLの発行と、ファイルの削除。画像をGo経由で返さない。
   - 部品（`internal/storage`、BE-10）：Supabase Storage の REST API を、サービス権限のキー（`apikey` ヘッダー）で呼ぶ。外部のパッケージは使わない。
     - `SignUpload`（アップロード用）、`SignRead`・`SignReadMany`（読み取り用。1件・まとめて1回で）、`Delete`（ファイルの削除。1回に1000件ずつ送る）。バケットは `drops`。
     - 返す URL は `<SUPABASE_URL>/storage/v1/object/...` の絶対 URL で、期限（`STORAGE_SIGNED_URL_TTL_SECONDS`、仮：10分）を一緒に返す。アップロード用の URL は Supabase 側で期限が2時間に決まる（開発用 Supabase で確かめた。指定する方法は見つかっていない）ので、返す期限より長く使える。
     - `NewObjectPath` でパス（`<user_id>/<uuid>.<拡張子>`）を作り、`IsOwnedBy` で自分のフォルダのパスかを確かめる。
     - エラーには処理名と HTTP ステータスだけを含め、署名付き URL・パス（利用者 ID を含む）・キー・Storage の応答本文は含めない。`SignedURL` は文字列にしたりログに渡したりしても URL を出さない。
   - `/v1/uploads`（`internal/upload`、API-02）：ボディの形の誤り（`kind` が `image`・`audio` 以外、`size_bytes` が 1 未満など）は Huma の検証が 400 にし、ハンドラーは `kind` と `content_type` の組み合わせとサイズの上限（`upload.ImageMaxBytes`・`upload.AudioMaxBytes`。DEC-08 で決まった値なので設定値にしない）を確かめる。`content_type` は `mime.ParseMediaType` でパラメーター（`;codecs=opus` など）を除き、小文字にして比べ、拡張子もここから決める。`server.Deps.Storage`（本番は `storage.Client`）の `SignUpload` を使う。Storage の失敗は 500（発行の途中でクライアントが切断したら、§5 の仕組みで 499 になる）。
   - Drop を置く（`POST /v1/drops`）は `internal/drop` の `place.go` にある（API-03）。骨組み（API-03-0）で入出力の型（`PlaceRequest`・`PlaceResult`）と登録を作り、処理（`placeDrop`）を API-03-1 で書いた。成功は 201（`DefaultStatus`）。認可は `auth.Agreed|auth.Poster`（ニックネームが未設定なら 403 `nickname_required`。`Active` は第2段階）。固有のエラーは 422（位置の失敗）。`position` 以外は任意で null も受け付け、本文の 140 字と音声の 15000 ミリ秒は Huma のタグで、前後の空白・ハンドルネームの文字数・中身が1つもない・音声の長さの有無・自分のフォルダのパスかはハンドラーで確かめる。依存に、地図に出す位置をぼかす `location.Blurrer`（`server.Deps.Blurrer`。BE-09）を足した。処理は、ボディの確認（`checkPlaceRequest`）→ 表示名を決める → 1つのトランザクション（`database.InTx`。期限は `dbTimeout` 5秒）で、位置の確認（`location.Verify`）→ ぼかす（`Blurrer.Blur` を1回）→ `InsertDrop`（`backend/queries/drop_place.sql`。`location` に送られてきた位置、`display_location` にぼかした位置を入れ、`id` と `expires_at` を返す）の順に行う。ボディの誤りは位置の確認より前に 400 `invalid_request` で断るので、位置の記録は残らない。位置の確認で断ったときはロールバックし、位置の記録も取り消す。本文は前後の空白（ニックネームと同じ `me.IsTrimSpace`）を除いて空なら断り、保存するのは送られてきたままの本文。ハンドルネームはニックネームと同じ確かめ方（`me.NormalizeNickname`。前後の空白を除いて 1〜16 字）で、除いた後の値を表示名にする。ハンドルネームがなければ、認可の確認の時点の行（`auth.CurrentProfile`）のニックネームを表示名にする。`image_path`・`audio_path` は `storage.IsOwnedBy` で自分のフォルダのパスかを確かめ、そうでなければ 400 `invalid_request`（仕様書は「自分のフォルダのパス」とだけ書いているので推定）。Storage にファイルがあるか、拡張子が画像・音声のものかは確かめない。`audio_path` がないのに `audio_duration_ms` だけあれば、長さは保存しない。寿命（`expires_at`）は Go の時刻（`h.now()`）から 24 時間で、SQL に渡す。`drop_markers` の行は `drops` のトリガーが作る。
   - `/v1/drops`（`internal/drop`）：拾う（`POST /v1/drops/{id}/catch`）と読む（`GET /v1/drops/{id}`）は `read.go` にある（API-04）。骨組み（API-04-0）の後、拾う（`catchDrop`）を API-04-1、読む（`getDrop`）を API-04-2 で書いた。拾うは、1つのトランザクション（`database.InTx`。期限は `dbTimeout` 5秒）で、位置の確認（`location.Verify`）→ `GetCatchableDrop`（`backend/queries/drop_read.sql`。表示中で寿命が残る Drop を `for share` で読み、正確な位置との距離が 25m ＋ 誤差 以内かも返す。時刻は Go から渡す）→ 自分の Drop でなければ `InsertCatch`（`on conflict do nothing`）の順に行う。行がなければ 404 `not_found`、範囲外なら 422 `out_of_range` で、どちらもロールバックして位置の記録も取り消す。署名付き URL はコミットした後で発行し（トランザクションの中で Storage を待たない）、失敗したら 500（拾った記録は残るが、もう一度拾っても結果は変わらない）。読むは、位置を使わず、`GetReadableDrop`（表示中で寿命が残り、自分の Drop か拾った記録（`catches`）がある Drop を読む。時刻は Go から渡す）を1回呼ぶだけなので、トランザクションは張らない（期限は `dbTimeout`）。行がなければ 404 `not_found`（拾っていない他人の Drop・寿命が尽きた・非表示・存在しないを区別しない。非表示の自分の Drop は、本人にも 404 で中身を見せない）。行からレスポンスを作る部分（`view.go` の `dropContent` → `view`）は、拾うと読むで共通にし、署名付き URL の発行に失敗したら 500。依存は `server.Deps` の DB・位置の確認・Storage（`drop.ReadSigner`。画像と音声の読み取り用の署名付き URL を `SignReadMany` で1回で発行する）。パスの ID は `format:"uuid"` で Huma が検証し、UUID でなければ 400 `invalid_request`（入力の型に直接書く。共通の構造体に埋め込むと Huma が `format` を検証しない）。レスポンスの `dropView` は、投稿者の ID・正確な位置・作成日時・O2 の回数を持たない。
   - 拾った Drop の一覧（`GET /v1/me/catches`）は `internal/drop` の `catches.go` にある（API-07。パスは `/v1/me` だが、Drop の一覧なので `internal/drop` に置く）。`listCatches` は、`backend/queries/drop_catches.sql` の `ListCatches` で、自分が拾った（`catches`）Drop のうち表示中（`status = 'active'`）で寿命が残っているものを、`expires_at` の早い順（同じなら ID 順）に読む。拾った後に非表示になったものは返さない。`in_range` は、正確な位置（`location`）との距離が 25m ＋ 誤差 以内かを同じ問い合わせで判定し（`GetCatchableDrop` と同じ）、クエリで位置を渡さなかったときは引数に 0 を渡して結果を使わず null にする。この位置は判定にだけ使い、位置の確認（`location.Verify`）は通さず、`user_last_positions` も更新しない。`display_position` はぼかした位置（`display_location`）の緯度・経度で、投稿者の ID と正確な位置は列としても返さない。読むだけなのでトランザクションは張らず、期限は `dbTimeout`。時刻は Go の `h.now()` から渡す。何も拾っていなければ `items` は空の配列（null にしない）。一覧の項目（`DropListItem`・`DropPreview`・`DisplayPosition`）と、SQL の行から項目を作る `listItem` は `view.go` に置き、`GET /v1/me/drops`（API-06）でも使う。クエリの位置（`lat`・`lng`・`accuracy_m`）は任意で、範囲は Huma のタグで検証し、渡したかどうかは入力の型の `Resolve`（`positionQuery`）で確かめる。一部だけを渡したときは 400 `invalid_request`（仕様書に書かれていないため、docs/api/README.md §5 の「入力の形の誤りは 400」に合わせた）。依存は DB と時刻だけなので、`server.Deps` は変えていない。
   - 自分の Drop（`GET /v1/me/drops`・`DELETE /v1/drops/{id}`）は `internal/drop` の `mine.go` にある（API-06）。骨組み（API-06-0）で入出力の型と登録を作り、一覧（`listMyDrops`）を API-06-1、削除（`deleteDrop`）を API-06-2 で書いた。`listMyDrops` は、`backend/queries/drop_mine.sql` の `ListMyDrops` で、自分が置いた（`author_id` が自分の）Drop のうち表示中（`status = 'active'`）で寿命が残っているものを、`expires_at` の早い順（同じなら ID 順）に読む。非表示になったものは返さない（D1 に出さない。#225）ので、項目は拾った一覧と同じ `DropListItem` で、`status` は持たない。SQL の列は `ListCatches` とそろえ、行は `ListCatchesRow` に変換して `listItem` に渡す（列を片方だけ変えると変換がコンパイルできなくなる）。`in_range`・位置の扱い・トランザクションを張らないこと・空の配列は、拾った一覧と同じ。クエリの位置は拾った一覧と同じ（`positionQuery`）。`deleteDrop` は、`drop_mine.sql` の `DeleteMyDrop` を1回呼ぶ。この SQL は、Drop の行を `for update` でロックし、自分の（`author_id` が自分の）表示中で寿命が残っている Drop なら消して、行があったか（`found`）と消したか（`deleted`）を返す。確かめてから消すまでを1つの文で行うので、トランザクションは張らない（期限は `dbTimeout`。時刻は Go の `h.now()` から渡す）。行がなければ 404 `not_found`、行はあるが消せなければ 403 `forbidden`（他人の Drop・拾った他人の Drop・非表示になった自分の Drop・寿命が尽きた自分の Drop）。成功は仮で 204 No Content（`DefaultStatus`。仕様書で未定。本文のない出力 `&struct{}{}` を返す）。`drop_markers`・`catches`・`o2_events`・`reports` は連鎖で消え、画像・音声のパスは `drops` の削除のトリガー（`drops_enqueue_cleanup`、DB-09）が `storage_cleanup` に入れるので、ここでは Storage を呼ばない。依存は DB と時刻だけで、`server.Deps` は変えていない。sqlc は、CTE の中の `delete` の列を修飾しないと判別できない（ambiguous）ので、表に別名を付けている。
   - `/internal/storage-cleanup`（`internal/cleanup`、API-11）で削除待ちのファイルを消す（GitHub Actionsから呼ぶ）。`auth.RequireInternal` で登録し、共有の秘密鍵で認証して OpenAPI に載せない。依存は `server.Deps` の DB と Storage（`cleanup.Deleter`。本番は `storage.Client` の `Delete`）。`storage_cleanup` の行は、`drops` の削除のトリガー（`drops_enqueue_cleanup`、DB-09）が入れる。成功時のレスポンスは未定で、仮で 204 No Content。アップロードしたのに投稿されなかったファイルも掃除するかは未決。`cleanup`（API-11-1）は、`storage_cleanup` の行を古い順（`enqueued_at`、同じなら ID の順）に最大1000件読み（`ListStorageCleanup`。Storage の1回の削除の上限に合わせた）、同じパスを除いて `Deleter.Delete` で Storage から消してから、読んだ行を ID で消す（`DeleteStorageCleanup`。読んだ後に同じパスが入り直した行は残る）。途中で失敗しても行が残り、次の回にやり直せる（Storage は、もうないファイルをエラーにしない）。同時に2回呼ばれても同じファイルを2度消すだけなので、行はロックしない。DB の呼び出しの期限はそれぞれ5秒、Storage の呼び出しは `storage.Client` の HTTP の期限で切る。削除待ちがなければ Storage を呼ばない。失敗は 500。SQL は `backend/queries/storage_cleanup.sql`。
   - O2 を送る（`POST /v1/drops/{id}/o2`）は `internal/drop` の `o2.go` にある（API-05）。`sendO2` が、位置の確認から O2 の記録までを1つのトランザクション（`database.InTx`）で行う。順番は、位置の確認（`location.Verify`）→ タンク（`LockTank` で `profiles` の行を `for update` し、`o2_last_used_at` と `profile.TankRefill` から満タンかを Go で判定。満たなければ 409 `tank_not_full`）→ Drop（`GetO2TargetDrop`。拾った他人の Drop か自分の Drop で、表示中・寿命が残るものを `for update`。行がなければ 404、25m ＋ 誤差より遠ければ 422 `out_of_range`）→ 寿命を延ばす（`ExtendDropByO2`。`least(元の寿命 + 3時間, 今 + 7日)` を `greatest` で元の寿命より下げない）→ タンクを空にする（`UseTank`）→ `o2_events` に延びた秒数を記録（`InsertO2Event`）。SQL は `backend/queries/drop_o2.sql`。タンクを Drop より先に見るので、タンクが空なら Drop の有無に関係なく 409 になり、拾っていない Drop の存在を明かさない。タンクの判定には、`auth` がトランザクションの前に読んだ `profiles` の行を使わない（同時に送ったときに、2回とも満タンに見えるため）。O2 を送っても拾った記録（`catches`）は作らない。時刻はすべて Go の `h.now()` から渡す。固有のエラーは 404・409（`tank_not_full`）・422（位置の失敗と `out_of_range`）。`O2Tank` は `GET /v1/me` の `MeO2State` と同じ形。依存は拾うと同じ（DB・位置の確認・時刻）なので、`server.Deps` は変えていない。認可レベルは仕様では `Active` だが、`Active`（投稿停止中でない）は第2段階で効くもので `auth` にまだないため、`auth.Agreed` で登録している。
   - 通報（`POST /v1/drops/{id}/reports`）は `internal/drop` の `report.go` にある（API-08）。骨組み（API-08-0）で入力の型（`ReportRequest`）と登録を作り、処理（`reportDrop`）を API-08-1 で書いた。`reportDrop` は1つのトランザクション（`database.InTx`。期限は `dbTimeout`）で、`backend/queries/reports.sql` の `LockReportableDrop`（拾った（`catches` に行がある）表示中で寿命が残る Drop の行を `for update` でロック。行がなければ 404）→ `InsertReport`（`on conflict do nothing` で、0 行なら 409 `already_reported`。例外にしないのでトランザクションを中断させない）→ `CountOpenReporters`（未対応（`open`）の通報を、通報した人の数で数える）→ 3 件（`reportHideThreshold`、DEC-07）以上なら `HideReportedDrop`（`drops.status` を `hidden` に。地図の光の粒はトリガーが消す）の順に行う。Drop の行を先にロックするので、同時に通報されても数え漏れない。自分の Drop には拾った記録がないので、自分の Drop の通報も 404 になる（仕様書に書かれていないため決めた扱い。#177）。`detail` が空・空白だけ（`strings.TrimSpace` で空）なら NULL（補足なし）として入れる。DB の check（`btrim(detail) <> ''`）で断られて 500 にならないようにするため（同上）。空白以外を含むときは、前後の空白も送られたまま入れる。`created_at` も含め、時刻は Go の `h.now()` から渡す。`reason` は DEC-07 の6種類の `enum`（DB の `reports_reason_valid` と、フロントの `REPORT_REASONS` と合わせる）で、選択肢にない値・空・`detail` の 501 字以上は Huma の検証が 400 `invalid_request` にする（`maxLength` は文字で数えるので、DB の `char_length` と同じ）。成功は仮で 204 No Content（仕様書で未定）、固有のエラーは 404 `not_found`（拾っていない・存在しない・寿命が尽きた・非表示・自分の Drop を区別しない。推定）と 409 `already_reported`（同じ Drop を2回通報した）。依存は DB と時刻だけなので、`server.Deps` は変えていない。認可レベルは O2 と同じ理由で `auth.Agreed` で登録している。
   - 管理用 API（`/v1/admin/...`）は `internal/admin` にある（API-09）。3つとも `auth.Require(op, auth.Admin)` で登録し、OpenAPI のタグは `admin`。骨組み（API-09-0）で入出力の型・登録を作り、処理は子Issue（API-09-1〜3）で書いた（SQL は `backend/queries/admin.sql`）。`listReports`（API-09-1）は、`ListReports` の1つの SQL で通報と通報された Drop を読み（読むだけなのでトランザクションは張らない）、`status` を省略したら NULL を渡してすべての状態を返す。並びは `created_at` の新しい順（同じ時刻なら ID の大きい順）、件数の上限はない。寿命が尽きて定期の削除を待っている Drop への通報も返す。`report_count` は、その Drop への未対応（`open`）の通報を通報した人の数で数える（自動で非表示にするしきい値の `CountOpenReporters` と同じ数え方）。画像・音声の署名付き URL は、DB を読んだ後で、重ねないようにしたパスを `SignReadMany` の1回の要求でまとめて発行し、1つでも発行できなければ一覧ごと 500 にする（`drop` パッケージの `view` と同じ）。`resolveReport`（API-09-2）は、1つのトランザクション（`database.InTx`）で、通報の行から `drop_id` を読み（`GetReportDropID`、なければ 404）、Drop の行（`LockDropForResolve`）→ 通報の行（`LockReportForResolve`）の順に `for update` でロックしてから、通報が未対応かを確かめる（対応済みなら 409 で何も変えない）。Drop の行を先にロックするのは、通報（`drop.reportDrop`）と順番をそろえてデッドロックを避けるためで、2人の管理者が同時に対応しても後の人は 409 になる。`hide` は Drop を非表示にし（すでに非表示なら `hidden_at` は最初の時刻のまま）、同じ Drop への未対応の通報をまとめて `actioned` にする。`dismiss` は、Drop が表示中ならその通報だけを `dismissed` にし、非表示なら同じ Drop への未対応の通報をまとめて `dismissed` にして、寿命が残っていれば表示に戻す（`RestoreHiddenDrop`。寿命は延ばさない）。光の粒は DB のトリガーが消す・作り直す（DB-05・DB-13）ので、Go からは `drop_markers` を触らない。`reviewed_by` は管理者の利用者 ID、`reviewed_at` は `h.now()`。`deleteDrop`（API-09-3）は、`DeleteDropByAdmin` の1つの SQL で、状態（非表示）や寿命にかかわらず `drops` の行を消し（トランザクションは張らない）、消した行がなければ 404 `not_found` にする。光の粒・拾った記録・O2・通報は連鎖で消え、画像・音声のパスは削除のトリガー（`drops_enqueue_cleanup`、DB-09）が `storage_cleanup` に入れるので、Storage は呼ばない（`DELETE /v1/drops/{id}` と同じ）。一覧の項目（`AdminReportItem`）と通報された Drop（`AdminDrop`）は、管理者に返すものでも投稿者の ID と正確な位置を持たない。`status`（一覧の絞り込み）・`action`（`hide`・`dismiss`）・通報の理由は `enum` で、選択肢にない値、通報の ID が整数でない、Drop の ID が UUID でないときは Huma の検証が 400 `invalid_request` にする。resolve・delete の成功は 204 No Content、存在しない通報・Drop は 404 `not_found`、対応済みの通報への resolve は 409 `already_resolved`。一覧・対応・削除の細かい決まり（`status` の省略、並び順、`report_count` の数え方、非表示の Drop を `dismiss` で戻すこと）は [api/v1/admin.md](./api/v1/admin.md) にあり、各ハンドラーの TODO にも書いた。依存は DB（`server.Deps.DB`）と、一覧の画像・音声の署名付き URL を発行する `drop.ReadSigner`（`server.Deps.Storage`）で、どちらも `server.Deps` にすでにあるので、`Deps`・`cmd/api`・`buildHandler` は変えていない。
5. **エラー・OpenAPI**:
   - エラーはRFC 9457形式＋ `code` で返す（[api/README.md](./api/README.md#32-レスポンスとエラー)）。
   - Huma の `ErrorDetail` と `errors` 配列はAPIレスポンスに含めない（[logging-and-errors.md](./logging-and-errors.md#32-backend-の-api-エラーレスポンス)）。
   - 入力の検証は Huma に任せ、エンドポイントごとにボディを読み直さない。Huma が作る検証のエラー（422）、大きすぎるボディ（413）、読めない Content-Type（415）は、`internal/problem` が `huma.NewError` の中で `400 invalid_request` にする。ボディのキーは大文字小文字を区別して検証し（`huma.ValidateStrictCasing`）、スキーマにないキーは Huma の既定（`additionalProperties: false`）で断る。位置の失敗の 422 は `problem.New` で作るので、変わらない。
   - Huma は、`op.Errors` があり、パラメーターかボディを持つ操作の OpenAPI に 422 を足す。`problem.DocumentRequestErrors`（`apiconfig.Config` が `problem.Configure` で `OnAddOperation` に付ける）が、その 422 を 400 に付け替える。位置の失敗を返す操作は、`op.Errors` に自分で 422 を入れれば、422 も残る。
   - 5xx の原因のログと、クライアントの切断の扱いは、レスポンスを書き出す1か所（`problem.Transform`。`apiconfig.Config` が `problem.Configure` で Huma の Transformers に付ける）で決める（#154）。ハンドラーやミドルウェアは、切断かどうかを見ずに、原因の `err` を付けた 500（`huma.Error500InternalServerError("internal server error", err)` など）を返すだけでよい。
     - `huma.NewError`（`problem.newError`）はエラーを作るだけで、ログを出さない。原因はレスポンスに出さないフィールドに持つ。作っただけで書き出さないエラーや、作り直して `huma.WriteErr` に渡したエラーで、ログが重ならない。
     - 5xx を書き出すとき、リクエストの context が Canceled で、**かつ**原因が `context.Canceled` を包んでいれば、クライアントの切断として 499 にし、原因のログを出さない（アクセスログには WARN の 499 が残る）。どちらかが欠ければ 500 のまま記録する。DB の本当のエラーが切断と重なったとき、障害を 499 に埋もれさせないため。`profile.Store` などが付ける期限切れ（`context.DeadlineExceeded`）も 500。
     - それ以外の 5xx は、原因の型名（`error_type`）と、PostgreSQL のエラーなら SQLSTATE（`sqlstate`）を、1行の `error response` のログに出す（[logging-and-errors.md](./logging-and-errors.md#31-backend-のログ)）。
     - Huma は本文を変換してからステータスを書くので、499 への差し替えは `problem.Middleware`（ミドルウェアの最初に付ける）が行う。付けていない API では、切断も 500 として記録する（障害を見逃さない側に倒す）。ハンドラーのテストでも、`problem.Configure` と `problem.Middleware` を付ける。
     - Huma を通らない `problem.Write`（chi の 404、panic の 500）は原因を持たないので、原因のログは出さない（panic は `middleware.Recover` がログに出す）。
   - リポジトリ直下で `go -C backend run ./cmd/openapi` を実行してHumaから `backend/openapi.json` を出力し、Orvalでフロントの型とFetch関数を生成する。`go -C backend` が生成コマンドの作業ディレクトリを `backend/` に固定する。CIで生成差分を検査する。
6. **CORS・レート制限**:
   - CORSはフロントのURL（`*.workers.dev` のオリジン）だけ許可する。ワイルドカード（`*.workers.dev` 全体）は許可しない。利用者ごとに総リクエスト数の上限をかける。
   - CORS（`internal/middleware/cors.go`、go-chi/cors）：`CORS_ALLOWED_ORIGINS` のオリジンと完全一致したものだけ許可する。メソッドは `GET`・`POST`・`PATCH`・`DELETE`、ヘッダーは `Authorization`・`Content-Type`。認証は Cookie を使わないので、credentials は許可しない。`Retry-After` をフロントから読めるようにする。プリフライトの結果は 600 秒キャッシュさせる。
   - レート制限（`internal/ratelimit`、go-chi/httprate）：認証済みの利用者ごとに、1分あたり `RATE_LIMIT_PER_MINUTE` 回（仮：60回）まで受け付け、超えたら `429 rate_limited` と `Retry-After` を返す。認証のない操作（`/health`）と、401 で断ったリクエストは数えない。カウンターはインスタンスのメモリにあるので、Cloud Run のインスタンスごとに数える（最大 2 インスタンスなので、実際の上限は最大で 2 倍）。

### 守るべき決まり
- **WebSocketを持たない**。リアルタイムはすべてSupabase Realtimeに任せる。
- **投稿者のIDと正確な位置をレスポンスに含めない**。
- ロガーは個人情報を出さない（[logging-and-errors.md](./logging-and-errors.md)）。
- 各エンドポイントのPRには、統合テストとフロント用の型の再生成を含める。画面の実装は、対応するFEタスクで行ってよい。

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
| 位置のぼかしの幅（`LOCATION_BLUR_RADIUS_M`） | 地図に出す位置をずらす最大の距離（仮：5m） |
| 利用者ごとのリクエスト数の上限（`RATE_LIMIT_PER_MINUTE`） | 1分あたりの回数（仮：60回） |

起動時に読み込むのは次の12です（`DATABASE_URL` は BE-01、`SUPABASE_URL` は BE-04、位置の確認のしきい値は BE-08、CORS とリクエスト数の上限は BE-05、サービス権限のキーと署名付きURLの期限は BE-10、内部APIの秘密鍵は BE-16、ぼかす幅は BE-09 で追加）。

| 環境変数 | 説明 | 省略時 |
| :--- | :--- | :--- |
| `PORT` | 待ち受けるポート。Cloud Runが指定する | `8080` |
| `LOG_LEVEL` | ログの最低レベル（`debug`・`info`・`warn`・`error`） | `info` |
| `DATABASE_URL` | DBの接続文字列。未設定ならエラーで起動しない。起動時に接続を確かめ、失敗したら起動を止める | 必須 |
| `SUPABASE_URL` | SupabaseのプロジェクトURL。`https://` で始まらなければエラーで起動しない。起動時にJWKSを取得し、失敗したら起動を止める | 必須 |
| `SUPABASE_SERVICE_ROLE_KEY` | Supabaseのサービス権限のキー。新しい形式のsecret keyでなければ（`sb_secret_` で始まらなければ）エラーで起動しない | 必須 |
| `INTERNAL_API_SECRET` | 内部API（`/internal/...`）の共有の秘密鍵。空ならエラーで起動しない | 必須 |
| `STORAGE_SIGNED_URL_TTL_SECONDS` | Storageの署名付きURLの有効期限（秒）。正の整数でなければエラーで起動しない | `600`（仮。[api/README.md](./api/README.md#6-未決事項) の未決） |
| `LOCATION_BLUR_RADIUS_M` | 地図に出す位置（`display_location`）を、元の位置からずらす最大の距離（m）。正の数でないか、10 を超える（`location.MaxBlurRadiusM`。根拠は [db.md](./db.md#46-ぼかした位置の計算go側)）とエラーで起動しない | `5`（仮。QA-01の実測から見直す） |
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
| Lint | `go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0 run`（設定は `.golangci.yaml`。CIと同じ版を使う） |
| テスト | `go test ./...` |
| ビルド | `go build ./...` |
| コンテナのビルド | `docker build -t airdrop-api .` |
| sqlcの生成 | リポジトリ直下で `docker run --rm -v "${PWD}:/src" -w /src/backend sqlc/sqlc:1.30.0 generate`（CIは `.github/workflows/sqlc.yaml`） |

CI（`.github/workflows/backend.yaml`）でも、`backend/` かワークフロー自身を変えたPRとmainへのpushで、`go vet`、golangci-lint、テスト、ビルドを行います。Goの版は `go.mod` から読みます。

### 統合テスト

DBを使うテストは、開発用Supabase（`DATABASE_URL`）に接続します（BE-07）。部品は `internal/testutil` にあります。

- `testutil.NewTx(t)` でトランザクションを張り、テストが終わったら必ずロールバックします。開発用Supabaseは開発者と共有していて、`drop_markers` はRealtimeで配信されるため、テストのデータはコミットしません。
  - 例外として、同時に動く2つのトランザクションを確かめるテスト（O2 の行ロックの `TestSendO2_Concurrent`）だけは、ロールバックでは再現できないので、`testutil.Pool(t)` でデータをコミットし、`testutil.CleanupUsers` でテストの終わりに消します（`auth.users` を消すと、つながる行も cascade で消える）。テストの Drop がしばらく地図に出ることがあります。ほかのテストでは使いません。
- テスト用の利用者は、同じトランザクションの中で `auth.users` に行を足して作ります（`testutil.CreateUser` は `profiles` も作り、`testutil.CreateAuthUser` は `auth.users` だけを作る）。メールアドレスなどの個人情報は入れません。
- テスト用の Drop は `testutil.CreateDrop(t, tx, testutil.DropSpec{...})` で作ります（位置の既定はキャンパスの中央付近 `testutil.CampusCenterLat`・`CampusCenterLng`）。位置の確認を通すテストでは、先に `testutil.RequireCampus` で `campus` の行があることを確かめます。
- トランザクションの中では `now()` が変わりません。時刻を使う判定（移動速度、O2の7日上限など）は、SQLの `now()` に頼らず、Goから時刻を引数で渡して確かめられるようにします。
- `DATABASE_URL` がなければ、手元では統合テストを飛ばします（`t.Skip`）。CI（`CI=true`）では失敗させます。CIはリポジトリの Secret `DATABASE_URL` を読みます。
- 手元で統合テストを流すときは、`DATABASE_URL` を環境変数に入れて `go test ./...` を実行します。開発用Supabaseに最新のマイグレーションが当たっていないと失敗します。

### ハンドラーのテスト

エンドポイントの単体テストは、道具（`internal/testutil` の `handler.go`）を使い、**そのエンドポイントの業務のルールだけ**を書きます（BE-13）。

```go
func newTestAPI(t *testing.T, s Signer) humatest.TestAPI {
	api := testutil.NewHandlerAPI(t, testutil.FixedProfile(testutil.AgreedProfile()))
	New(s).Register(api)
	return api
}

rec := testutil.Send(t, newTestAPI(t, s), testutil.Request{Method: http.MethodPost, Path: "/v1/uploads", Body: body})
testutil.ExpectProblem(t, rec, problem.InvalidRequest)
```

- `testutil.NewHandlerAPI(t, profiles)`：本番と同じ設定とミドルウェアの API を作ります。トークンは検証せず、その値（UUID）を利用者 ID として扱います。`profiles` は認可のミドルウェアが返す `profiles` の行で、決まった行でよければ `testutil.FixedProfile(testutil.AgreedProfile())` などを渡します。
- リクエスト：`testutil.Bearer()`（humatest の `Get`・`Post` に渡すヘッダー）、`testutil.Send`（context・利用者・生のボディを指定して送る）、`testutil.JSON`（値をボディの文字列にする）。
- レスポンス：`testutil.ExpectStatus`、`testutil.ExpectProblem`（ステータスと `code` を確かめる）、`testutil.DecodeJSON`、`testutil.CaptureProblemLogs`（5xx の原因のログに個人情報などが出ないかを見る）。

次のことは、全エンドポイントに共通なので、各ハンドラーのテストでは書きません。

- **認証・同意・OpenAPI**：`internal/server` の `endpoints_test.go` が、`RegisterAll` に登録したすべての操作に対してまとめて確かめます。新しいエンドポイントを登録すると、自動で対象になります。
  - OpenAPI：認証のある操作に 401・429・500 が、同意が要る操作に 403 が、入力のある操作に 400 が載ること。422 は、`op.Errors` で自分で宣言した操作にだけ載ること。
  - 動き：トークンがなければ 401、同意が要る操作で未同意なら 403。どちらも、ハンドラーと依存を呼ぶ前に断ること。
- **クライアントの切断（499）と 5xx のログ**：`problem.Transform` が1か所で扱い、`internal/problem` のテストで確かめます。ハンドラーは、原因の `err` を付けた 500 を返すだけでよいです。

### APIの受け入れテスト

API-01〜11 の受け入れテストは `backend/acceptance/` にあります（ビルドタグ `acceptance`。普段の `go test ./...` と CI では動きません）。API の子Issue（[development-plan.md](./development-plan.md#44-バックエンドタスク)）の PR は、その子Issueに書かれた受け入れテストが通ることを、親の API タスクは、そのタスク ID の受け入れテストがすべて通ることを完了条件にします。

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

---

## 6. 定期実行（GitHub Actions）

Cloud Run は最小インスタンス数 0 で常駐せず、Supabase Free は 7 日間アクティビティがないと一時停止されるため、定期実行は GitHub Actions（`.github/workflows/scheduled.yaml`、OPS-04）で行います。

- **スケジュール**：毎日 午前 4:15 JST（`15 19 * * *` UTC）。手動実行（`workflow_dispatch`）にも対応しています。
- **ジョブ構成**（2 つは独立して実行され、片方が失敗してももう片方は止まりません）：
  - `supabase-ping`：`NEXT_PUBLIC_SUPABASE_URL` の `/rest/v1/campus?select=id&limit=1` に `apikey` ヘッダー（`NEXT_PUBLIC_SUPABASE_PUBLISHABLE_KEY`）を付けて GET します。publishable key（`sb_publishable_…`）は JWT ではないため、`Authorization` ヘッダーは付けません。`campus` は RLS でログイン済みのみ参照可のため 0 件（`[]`）が返りますが、PostgREST 経由で DB クエリが走り Supabase の停止防止になります。
  - `storage-cleanup`：`NEXT_PUBLIC_API_URL` の `POST /internal/storage-cleanup`（API-11）を `Authorization: Bearer <INTERNAL_API_SECRET>` で呼び出し、削除待ちの Storage ファイルを掃除します。秘密鍵がコマンドライン引数に出ないよう、`curl --config -`（標準入力）経由でヘッダーを渡します。
- **ログとセキュリティ**：リポジトリを読む必要がないため `permissions: {}` とし、レスポンス本文は破棄して HTTP ステータスコード（2xx で成功）のみをログに出します。
