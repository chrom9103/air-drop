# 内部 API・死活監視 仕様 (`/internal`, `/health`)

本ドキュメントは、利用者向けではないエンドポイントの仕様です。`/internal/...` はOpenAPIの仕様書に載せません。

---

## POST `/internal/storage-cleanup`

削除待ちのファイル（`storage_cleanup`）をStorage APIで消し、行を削除します。

* **認可レベル**: `Internal`
* **リクエストヘッダー**:
  ```http
  Authorization: Bearer <共有の秘密鍵>
  ```
* **呼び出し元**: GitHub Actionsの定期実行（`.github/workflows/scheduled.yaml`、OPS-04）。Cloud Runは最小インスタンス数0で常駐しないため、Supabaseの停止防止pingと同じ仕組みで呼び出す。
* **レスポンス**: 未定（仮で `204 No Content`。本文なし。API-11-0）
* **エラー**: 秘密鍵がない・違う・利用者のJWTのときは `401 unauthorized`
* 1回に扱うのは、古い順に最大1000件（Storageの1回の削除の上限に合わせた）。残りは次の回に消す。DBの呼び出しの期限は5秒。
* Storageから消してから行を削除する。途中で失敗しても行が残り、次の回にやり直せる（もうないファイルはエラーにならない）。

---

## GET `/health`

死活監視用です。

* **認可レベル**: `Public`（認証なし）
* **レスポンス**: 未定

---

## 未決事項

- [ ] アップロードしたのに投稿されなかったファイルも、このエンドポイントで掃除するか
