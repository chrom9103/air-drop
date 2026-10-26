# 内部 API・死活監視 仕様 (`/internal`, `/healthz`)

本ドキュメントは、利用者向けではないエンドポイントの仕様です。`/internal/...` はOpenAPIの仕様書に載せません。

---

## POST `/internal/storage-cleanup`

削除待ちのファイル（`storage_cleanup`）をStorage APIで消し、行を削除します。

* **認可レベル**: `Internal`
* **リクエストヘッダー**:
  ```http
  Authorization: Bearer <共有の秘密鍵>
  ```
* **呼び出し元**: GitHub Actionsの定期実行（OPS-04）。Cloud Runは最小インスタンス数0で常駐しないため、Supabaseの停止防止pingと同じ仕組みで呼び出す。
* **レスポンス**: 未定

---

## GET `/healthz`

死活監視用です。

* **認可レベル**: `Public`（認証なし）
* **レスポンス**: 未定

---

## 未決事項

- [ ] アップロードしたのに投稿されなかったファイルも、このエンドポイントで掃除するか
