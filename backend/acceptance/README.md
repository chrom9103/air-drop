# API の受け入れテスト（API-01〜API-11）

API-01〜API-11 を実装する前に、仕様書（[docs/api/](../../docs/api/README.md)、[docs/db.md](../../docs/db.md)）を正として書いたテストです。
**API の子Issue（`API-xx-0`、`API-xx-1`…）の PR は、その子Issueに書かれた受け入れテストが通ることを、親の API タスクは、そのタスク ID の受け入れテストがすべて通ることを完了条件にします**（[docs/development-plan.md](../../docs/development-plan.md#44-バックエンドタスク)）。

## 実行のしかた

`backend/` で、`DATABASE_URL`（開発用 Supabase）を環境変数に入れて実行します。ビルドタグ `acceptance` を付けたときだけ動き、普段の `go test ./...` と CI では動きません。

```sh
go test -tags acceptance ./acceptance/                     # すべて
go test -tags acceptance ./acceptance/ -run '^TestAPI04_'  # 1つの API だけ
go test -tags acceptance ./acceptance/ -list '^TestAPI'    # テストの一覧（DB につながない）
```

| タスク | エンドポイント | コマンド（`-run` の値） | ファイル |
| :--- | :--- | :--- | :--- |
| API-01 | `GET /v1/me`、`POST /v1/me/guidelines-agreement`、`PATCH /v1/me` | `^TestAPI01_` | `api01_me_test.go` |
| API-02 | `POST /v1/uploads` | `^TestAPI02_` | `api02_uploads_test.go` |
| API-03 | `POST /v1/drops` | `^TestAPI03_` | `api03_post_drop_test.go` |
| API-04 | `POST /v1/drops/{id}/catch`、`GET /v1/drops/{id}` | `^TestAPI04_` | `api04_catch_test.go` |
| API-05 | `POST /v1/drops/{id}/o2` | `^TestAPI05_` | `api05_o2_test.go` |
| API-06 | `GET /v1/me/drops`、`DELETE /v1/drops/{id}` | `^TestAPI06_` | `api06_my_drops_test.go` |
| API-07 | `GET /v1/me/catches` | `^TestAPI07_` | `api07_catches_test.go` |
| API-08 | `POST /v1/drops/{id}/reports` | `^TestAPI08_` | `api08_reports_test.go` |
| API-09 | `GET /v1/admin/reports`、`POST /v1/admin/reports/{id}/resolve`、`DELETE /v1/admin/drops/{id}` | `^TestAPI09_` | `api09_admin_test.go` |
| API-10 | `DELETE /v1/me` | `^TestAPI10_` | `api10_delete_account_test.go` |
| API-11 | `POST /internal/storage-cleanup` | `^TestAPI11_` | `api11_storage_cleanup_test.go` |

開発用 Supabase に、そのテストが使うテーブルのマイグレーションが当たっている必要があります。足りなければ、どのタスクのマイグレーションが要るかを示して失敗します（例：`storage_cleanup` は DB-09）。

## しくみ

- **サーバー全体をプロセスの中で動かす**：`buildHandler`（`harness_test.go`）がハンドラーを組み立て、`httptest` で HTTP のリクエストを送ります。内部のパッケージの型ではなく、HTTP の入出力だけを確かめます。
- **データを残さない**：DB はテストごとのトランザクション（`testutil.NewTx`）で、最後に必ずロールバックします。開発用 Supabase は公開環境と共有で、`drop_markers` は Realtime で配信されるためです（[docs/backend.md](../../docs/backend.md) の統合テスト）。
- **JWT**：`testutil.NewIssuer` の鍵で署名します（`harness.bearer`）。本物の Supabase からは取りません。iss は、サーバーに `SUPABASE_URL` として渡す偽の Supabase の URL（`<URL>/auth/v1`）に合わせます。
- **偽の Supabase**：Storage（署名付き URL、ファイルの削除）と Auth の管理 API（利用者の削除）はロールバックできないので、`fakeSupabase`（`fakesupabase_test.go`）が受けます。JWKS もここで配ります。サーバーには `SUPABASE_URL` の代わりにこの URL を渡します。
- **API ごとに独立**：同意、ニックネーム、管理者、Drop、拾った記録、通報などの前提は、テストする API を通さず DB に直接作ります（`fixtures_test.go`）。そのため、ほかの API ができていなくても、1つの API のテストを流せます。
- **404 を期待するテストには対照を入れる**：ルートがないときも 404 `not_found` になるので、同じテストで「正しい Drop なら成功する」ことも確かめます。実装がないのに通ってしまうのを防ぐためです。
- **ログの確認**：テストの最後に、トークン、ニックネーム、本文、署名付き URL などがログに出ていないことを確かめます（[docs/logging-and-errors.md](../../docs/logging-and-errors.md)）。

## 実装の PR でやること

1. サーバーが新しい依存（内部 API の秘密鍵など）を受け取るようになったら（`server.Deps` にフィールドを足したら）、`buildHandler` の中だけを書き換えて、`appDeps` の値を渡します。ほかのテストのファイルは書き換えません。
2. 実装の都合で Supabase の別の API を使うときは、`fakesupabase_test.go` に足します（想定していないリクエストはテストのログに出ます）。
3. 子Issueに書かれた受け入れテスト（例：`go test -tags acceptance ./acceptance/ -run '^TestAPI04_(Get|GetAfterGone|GetMedia)$'`）を実行し、結果を PR に書きます。親の API タスクを閉じる前に、`-run '^TestAPIxx_'` がすべて通ることを確かめます。

テストを通すためだけにテストを消したり緩めたりしません。仕様が変わったときは、仕様書とテストを同じ PR で直します。

## 仮の値と推定

仕様書で未決・未定の値は `provisional_test.go` にまとめています。値が決まったら、ここと仕様書を同じ PR で直します。

- 移動速度の上限（仮：秒速10m）は、しきい値から十分離れた速度（2 倍以上・10 分の 1 以下）だけで確かめます。サーバーは今の時刻に Go の時刻を使うので、直前の位置の時刻も Go の時刻で入れます（`setLastPosition`）。
- 成功時のステータスコードが未定のエンドポイント（同意、削除、通報、対応、内部 API）は、2xx かどうかだけを確かめます。
- 仕様書に書かれていない期待値（他人のフォルダのパスの `code`、拾っていない Drop の通報、管理用 API で存在しないものを指定したとき）は、`presumed...` の名前で推定として置いています。

## 確かめないこと

- `403 suspended`（投稿停止。F2、第2段階）
- `429 rate_limited`（BE-05）
- 同時に2回 O2 を送ったときの行ロック（1つのトランザクションの中では再現できない。`internal/drop` の統合テスト `TestSendO2_Concurrent` で確かめる。#55 の受け入れ条件）
- Storage への実際のアップロードとダウンロード（偽の Supabase を使うため）
- 拾っていない他人の Drop への O2 が 404 になること（決まったが、`internal/drop` の統合テストで確かめる）
- 仕様書で未決の挙動（非表示の自分の Drop の中身、未同意の利用者のアカウント削除など）
