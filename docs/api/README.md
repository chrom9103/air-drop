# API 仕様（Go Backend）

本ドキュメントは、**AirDrop** のバックエンド（Go ＋ chi ＋ Huma）が提供する REST API（`/v1`）の公式仕様書です。
フロントエンド（Next.js）は、置く・拾う・O2を送るなどの操作をこの API を介して行います。地図の光の粒とキャンパスの範囲は、supabase-jsで `drop_markers` と `campus` を直接読むので、GoのAPIは使いません。

> [!NOTE]
> IDや時刻、座標はすべて仮の値です。リクエスト・レスポンスの正は、Humaが出力するOpenAPI（`openapi.json`）とします。仕様を変えたら本書とOpenAPIを同じPRで更新してください。

---

## 1. URLの方針

**独自ドメインは取得せず、各サービスの標準URLで公開します**（依頼者と合意済み）。GoのAPIは `/v1` の下に置き、**フロントとは別のURL（Cloud Runの標準URL）で公開します。フロントのURLにはAPIを一切置きません**。

| URL | 置くもの | 動かす場所 |
| :--- | :--- | :--- |
| `<ワーカー名>.<アカウント>.workers.dev/` | 画面（`/`、`/auth/callback`、`/admin`、`/guidelines`） | Cloudflare Workers（Next.js、OpenNext） |
| `<サービス名>-….<リージョン>.run.app/v1/...` | GoのAPI | Cloud Run |
| `<プロジェクト>.supabase.co` | 認証、光の粒の取得とRealtime、Storage | Supabase（supabase-jsが直接呼ぶ） |

- 開発環境と本番環境は分けず、ワーカーとCloud Runサービスは1つずつです（[requirements.md](../requirements.md#61-主な決定の経緯)）。
- URLはコードに書かず、環境変数で指定します（フロントはAPIのURL、GoはCORSで許可するフロントのURL）。フロントのURLは、Supabase AuthのRedirect URLにも登録します。

独自ドメインを取らない理由は、ドメインの取得・更新の費用と、DNSの管理の手間をなくすためです。一般公開はしないので、URLが覚えにくくても困りません。標準URLもHTTPSなので、スマホの位置情報も使えます。

フロントとAPIを別のURLにした理由は3つです。

- **「フロントから叩くAPI」はルートにも存在しない**：Supabaseの認証やRealtimeは、supabase-jsがSupabaseのドメインを直接呼ぶので、自分たちのドメインのURLには現れません。ルートにあるのは画面だけです（`/auth/callback` も、ログイン後に戻ってくるためのページです）。そのため、Next.jsのAPIルート（`/api/...`）は作らないことにします。
- **同じURLで `/v1` をGoに振り分けると、無料枠を削る**：フロントはCloudflare、GoはCloud Runで別の場所にあるので、同じURLに揃えるにはCloudflareのWorkerで中継する必要があります。APIのリクエストがすべてWorkersの無料枠（1日10万リクエスト）を消費します。AuthWebAppがingressで `/api/v1` を振り分けられるのは、k8sでフロントとバックエンドが同じ場所にあるからです。
- **別のURLでも困らない**：認証はCookieではなく `Authorization: Bearer` で送るので、CORSでフロントのURL（オリジン）を許可するだけで済みます。Cookieを使わないのでCSRF対策も不要です。

補足：GitHub Actionsから呼ぶ管理用の処理（Storageのファイル削除）は、利用者向けのAPIとは別に `/internal/...` に置き、OpenAPIの仕様書にも載せません。認証も利用者のJWTではなく、共有の秘密鍵で行います。

---

## 2. 認証・認可

### 認証ヘッダー

1. **ユーザー認証（Frontend → Backend）**:
   ```http
   Authorization: Bearer <SUPABASE_ACCESS_TOKEN>
   ```
   - `/v1` のすべてのエンドポイントで必須。
   - GoはSupabaseのJWKSで署名と有効期限を検証し、`sub` を利用者IDとして使う。`profiles` に行がなければ作成する。

2. **内部認証（GitHub Actions → Backend）**:
   ```http
   Authorization: Bearer <共有の秘密鍵>
   ```
   - `/internal/...` だけで使う。

### 認可レベル

各エンドポイントには以下の認可レベルを設定します。**Agreed** 以下のレベルは、すべて **Authenticated** と **Agreed** の条件を前提にします。**Poster** と **Active** はそれぞれ独立した条件で、エンドポイントごとに必要なものを組み合わせます（例：Dropを置くには Poster と Active の両方が必要、O2は Active だけ）。

| レベル | 条件 | 認可失敗時 |
| :--- | :--- | :--- |
| **Public** | 誰でもアクセス可能（未認証可） | - |
| **Authenticated** | 有効なSupabaseのアクセストークンがある | `401 unauthorized` |
| **Agreed** | ガイドラインに同意している | `403 guidelines_required` |
| **Poster** | ニックネームが設定済み | `403 nickname_required` |
| **Active** | 投稿停止中でない（F2、第2段階） | `403 suspended` |
| **Admin** | `profiles.role = 'admin'` | `403 forbidden` |
| **Internal** | 共有の秘密鍵による内部通信のみ | `401 unauthorized` |

- ガイドラインに同意していない利用者は、`GET /v1/me` と同意のエンドポイント以外を使えない。
- ニックネームが未設定の利用者は、Dropを置けない。
- 投稿停止中の利用者は、置く・O2を送る・通報ができない。
- Goはサービス権限でDBに接続しRLSを素通りするので、「自分のDropだけ削除できる」などの権限チェックは必ずGo側で行う。

---

## 3. 共通仕様

### 3.1. 位置の送り方

置く・拾う・O2を送るときは、リクエストの本文に現在地を入れます。一覧で「いま25m以内か」を知りたいときは、同じ項目をクエリ（`lat`、`lng`、`accuracy_m`）で渡します。

```json
{
  "position": { "lat": 35.5600, "lng": 139.4000, "accuracy_m": 18.5 }
}
```

- `accuracy_m` はブラウザのGeolocation APIが返す `coords.accuracy` をそのまま送る。
- 置く・拾う・O2を送るエンドポイントは、「位置の確認」（誤差の上限、キャンパスの範囲、移動速度）を通す（[db.md](../db.md#41-位置の確認共通go側)）。後の判定（`out_of_range` など）で断ったときは、位置の確認で記録した位置も取り消す。
- 一覧のクエリの位置は `in_range` の判定にだけ使い、位置の確認は通さない（位置も記録しない）。

### 3.2. レスポンスとエラー

- 成功時はJSONを返す。時刻はISO 8601形式のUTC（例：`2026-10-27T03:00:00Z`）。
- エラーはHumaの標準であるRFC 9457形式（`application/problem+json`）で返し、画面で使い分けるための `code` を追加する。新しいアプリなので、AuthWebApp（FastAPI形式）に合わせる必要はない。

```json
{
  "type": "about:blank",
  "title": "Unprocessable Entity",
  "status": 422,
  "detail": "drop is out of range",
  "code": "out_of_range"
}
```

- 画面に出す文言は、`code` をもとにフロントが決める（[§5](#5-エラーコードと画面表示)）。`detail` は開発者向けで、利用者には見せない。
- エラーレスポンスに Huma の `ErrorDetail` や `errors` 配列は含めない。入力値や検証メッセージを返さない。
- **投稿者のIDと正確な位置は、どのレスポンスにも含めない**。画面に出す名前は、Dropごとの `display_name` だけを返す。レスポンスの型に `author_id`・`reporter_id`・`reviewed_by`・`user_id`・`location`・`display_location`・`accuracy_m`・`image_path`・`audio_path`（Storage のパスは投稿者の ID を含む）と、利用者の位置の型（`Position`）が載っていないことは、CI の `backend/internal/server/response_leak_test.go` で確かめる（QA-03）。実際の応答は、各 API の受け入れテスト（`assertNoLeak`）で確かめる。
- エラーレスポンスに含めてよい情報は [logging-and-errors.md](../logging-and-errors.md) に従う。

### 3.3. レート制限

投稿件数の上限は設けない仕様です。ただし、スクリプトによる大量のリクエストからAPIと無料枠を守るため、利用者ごとに総リクエスト数の上限（値は未決）をかけ、超えたら `429 rate_limited` を返します。

- 当面は仮の値として、1分あたり60回にしています。環境変数 `RATE_LIMIT_PER_MINUTE` で変えられます（[backend.md](../backend.md#3-必要な環境変数backend)）。
- 数えるのは認証が要るエンドポイントだけで、キーは利用者のIDです。認証のないエンドポイントと、401 で断ったリクエストは数えません。
- 429 には `Retry-After`（秒）を付けます。ほかに `X-RateLimit-Limit`・`X-RateLimit-Remaining`・`X-RateLimit-Reset` も付きます。
- 数はAPIのインスタンスごとに数えるので、インスタンスが複数あるときは、実際の上限がそれより大きくなることがあります。

### 3.4. 署名付きURL

- 画像・音声はSupabase Storageの非公開バケットに置き、Goが署名付きURLを発行する。画像をGo経由で返さない。
- 読み取り用・アップロード用とも有効期限を短くする（案：10分）。期限が切れたら、`GET /v1/drops/{id}` を呼び直して新しいURLをもらう。
- 期限は設定値（`STORAGE_SIGNED_URL_TTL_SECONDS`）で、当面は仮の値の10分にしている（BE-10）。アップロード用のURLは Supabase 側で期限が2時間に決まるため（開発用 Supabase で確かめた。指定する方法は見つかっていない）、`expires_at` より長く使える。

---

## 4. エンドポイント一覧

GoのAPIは18本です（管理用と内部用を含む）。

| リソース | ベースパス | 説明 | 詳細仕様書 |
| :--- | :--- | :--- | :--- |
| **自分** | `/v1/me` | 自分の状態、同意、ニックネーム、アカウント削除、自分のDrop・拾ったDropの一覧 | [v1/me.md](./v1/me.md) |
| **アップロード** | `/v1/uploads` | 画像・音声のアップロード用の署名付きURL | [v1/uploads.md](./v1/uploads.md) |
| **Drop** | `/v1/drops` | 置く、拾う、読む、O2、通報、削除 | [v1/drops.md](./v1/drops.md) |
| **管理** | `/v1/admin` | 通報の一覧と対応、Dropの削除 | [v1/admin.md](./v1/admin.md) |
| **内部・死活監視** | `/internal`、`/health` | ファイルの掃除、死活監視 | [v1/internal.md](./v1/internal.md) |

| メソッド | パス | 内容 | 認可 | 位置 | 画面 |
| :--- | :--- | :--- | :--- | :--- | :--- |
| GET | `/v1/me` | 自分の状態（タンク、ガイドライン同意、権限） | Authenticated | — | 起動時、B1 |
| POST | `/v1/me/guidelines-agreement` | ガイドラインに同意する | Authenticated | — | A4 |
| PATCH | `/v1/me` | ニックネームを設定・変更する | Agreed | — | A4、D3 |
| DELETE | `/v1/me` | アカウントを削除する | Authenticated | — | D3 |
| POST | `/v1/uploads` | 画像・音声のアップロード用の署名付きURLを発行する | Agreed | — | C1 |
| POST | `/v1/drops` | Dropを置く | Poster、Active | 必須 | C1→C2 |
| POST | `/v1/drops/{id}/catch` | Dropを拾う。成功すると中身を返す | Agreed | 必須 | B3→B4 |
| GET | `/v1/drops/{id}` | 拾ったDropか自分のDropの中身を読む | Agreed | 任意 | B4（D1・D2から） |
| POST | `/v1/drops/{id}/o2` | O2を送る | Active | 必須 | B4、D1、D2 |
| POST | `/v1/drops/{id}/reports` | 通報する | Active | — | B4 |
| DELETE | `/v1/drops/{id}` | 自分のDropを削除する | Agreed | — | D1 |
| GET | `/v1/me/drops` | 自分のDropの一覧 | Agreed | 任意 | D1 |
| GET | `/v1/me/catches` | 拾ったDropの一覧 | Agreed | 任意 | D2 |
| GET | `/v1/admin/reports` | 通報の一覧 | Admin | — | F1 |
| POST | `/v1/admin/reports/{id}/resolve` | 通報に対応する（問題なし／非表示） | Admin | — | F1 |
| DELETE | `/v1/admin/drops/{id}` | 通報がなくてもDropを削除する | Admin | — | F1 |
| POST | `/internal/storage-cleanup` | 削除待ちのファイルを消す（GitHub Actionsから） | Internal | — | — |
| GET | `/health` | 死活監視 | Public | — | — |

- 「認可」列は、[§2](#認可レベル) の条件から導いたものです。Activeは第2段階で効くようになります。
- F2（投稿停止）用の `POST /v1/admin/users/{id}/suspend` は第2段階で追加します。
- **拾うと読むを分ける理由**：拾う（`catch`）は25m以内でないと失敗します。一度拾えば、その後は離れていても `GET` で読めます。拾っていない他人のDropを `GET` すると404を返し、存在も明かしません。
- **「拾う」をPOSTにする理由**：拾った記録（`catches`）を書き込む操作だからです。すでに拾ったDropをもう一度拾っても、結果は変わりません。

---

## 5. エラーコードと画面表示

位置に関する失敗はすべて422にまとめ、`code` で理由を区別します。文言は画面仕様の「状態とエラー表示」（[pages/states.md](../pages/states.md)）と「O2ボタンの状態」（[pages/README.md](../pages/README.md#31-o2ボタンb4d1d2共通)）に合わせています。

| HTTP | `code` | 意味 | 画面の表示（案） |
| :--- | :--- | :--- | :--- |
| 400 | `invalid_request` | 入力が不正（141字以上、音声が15秒超、中身が空など） | 該当する入力欄に表示 |
| 401 | `unauthorized` | トークンがない、または無効 | ログイン画面（A2）へ |
| 403 | `guidelines_required` | ガイドラインに未同意 | A4を表示 |
| 403 | `nickname_required` | ニックネームが未設定のままDropを置こうとした | ニックネームの設定画面（A4）を表示 |
| 403 | `suspended` | 投稿停止中（第2段階） | この操作はできません |
| 403 | `forbidden` | 権限がない（他人のDrop・非表示や寿命が尽きた自分のDropの削除、管理用API） | — |
| 404 | `not_found` | 存在しない、寿命が尽きた、非表示になった、まだ拾っていない（区別しない） | このDropは空気に溶けました |
| 409 | `tank_not_full` | O2タンクが満タンでない | タンクが満タンになると送れます（あと○分） |
| 409 | `already_reported` | 同じDropをすでに通報している | このDropはもう通報しています |
| 409 | `already_resolved` | 対応済みの通報に、もう一度対応しようとした（管理用 API） | この通報はもう対応済みです |
| 422 | `low_accuracy` | 位置の誤差が上限を超えている | 位置がはっきりしません。窓際か屋外で試してください |
| 422 | `out_of_campus` | キャンパスの外にいる | 相模原キャンパスの中で使えます |
| 422 | `out_of_range` | Dropから25m（＋誤差）より遠い | 近くに行くと送れます／近くに行くと拾えます |
| 422 | `position_rejected` | 移動速度が不自然（偽装の疑い） | 位置がはっきりしません。少し待ってから試してください |
| 429 | `rate_limited` | リクエストが多すぎる | 少し待ってから試してください |
| 500 | `internal_error` | サーバー内部の想定外のエラー（panic を含む） | 少し待ってから試してください |

- 入力の形の誤り（壊れたJSON、型の違い、必須のキーがない、知らないキーがある、大きすぎるボディ、JSONでない Content-Type、範囲外のパラメーター）も、すべて400 `invalid_request` にします。422は位置の失敗だけに使います。
- `position_rejected` は、偽装を検知したことを利用者にははっきり伝えず、`low_accuracy` と同じような文言にします。しきい値を探られにくくするためです。
- 404で理由を区別しないのは、拾っていないDropの存在や、非表示にされたことを明かさないためです。
- フロントエンドのクライアントが、通信の失敗とタイムアウトに付けるクライアント専用の `code` が `network_error` です（APIは返さない）。文言は案で、`frontend/src/lib/api/error-messages.ts` に置く。
- 利用者が画面を離れるなどして中断した通信は、エラーの画面表示をせず中断として扱う（フロントエンドは呼び出し側の reason をそのまま投げる。[frontend.md](../frontend.md) §2）。
- 2xx の応答が型どおりでない（本文が空、JSONでない、null）場合も、クライアント側で `internal_error` として扱う。

---

## 6. 未決事項

- [x] ドメイン：独自ドメインは取得せず、フロントは `*.workers.dev`、APIは `*.run.app` の標準URLで公開する
- [x] 画像・音声の形式とサイズの上限（画像はWebPかJPEGで1MB、音声はWebM（Opus）かMP4（AAC）で512KB。DEC-08。[v1/uploads.md](./v1/uploads.md)）
- [ ] アップロードしたのに投稿されなかったファイルの掃除（一定時間後に `/internal/storage-cleanup` で消すなど）
- [ ] 署名付きURLの有効期限（案：10分。BE-10で仮の値 10分のまま設定値にした。アップロード用は Supabase 側の期限（2時間）より短くできないため、短くする方法も決める）
- [ ] 利用者ごとのリクエスト数の上限値（BE-05で仮の値 1分あたり60回のまま設定値にした）
- [x] 通報理由の選択肢（`reason` の値。6種類に確定。DEC-07。[v1/drops.md](./v1/drops.md#post-v1dropsidreports)）
- [x] 自分のDropが非表示になったとき、`GET /v1/drops/{id}` で投稿者本人には中身を見せるか（見せない。本人にも404。[v1/drops.md](./v1/drops.md#未決事項)）
- [ ] OpenAPIの仕様書を公開するか（公開環境では非公開にし、CIで型を生成するときだけ使う案）
- [x] ガイドラインに未同意の利用者が、`DELETE /v1/me`（アカウント削除）を使えるようにするか（使える。認可レベルは Authenticated。API-10-1。[v1/me.md](./v1/me.md#delete-v1me)）
- [ ] 各エンドポイントの成功時のステータスコード（`POST /v1/drops` の201以外は未定）と、本書で「未定」としたリクエスト・レスポンスの形
