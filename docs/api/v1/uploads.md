# アップロード API 仕様 (`/v1/uploads`)

本ドキュメントは、画像・音声をSupabase Storageへアップロードするための署名付きURLの発行に関する API 仕様です。

---

## POST `/v1/uploads`

画像・音声のアップロード用の署名付きURLを発行します（C1）。

* **認可レベル**: `Agreed`

### リクエストボディ
```json
{ "kind": "image", "content_type": "image/webp", "size_bytes": 148000 }
```

| フィールド | 型 | 必須 | 説明 |
| :--- | :--- | :---: | :--- |
| `kind` | string | ○ | `image` か `audio` |
| `content_type` | string | ○ | ファイルの形式 |
| `size_bytes` | integer | ○ | ファイルのサイズ |

### レスポンス (200 OK)
```json
{
  "path": "6f1c.../a3b9....webp",
  "upload_url": "https://<プロジェクト>.supabase.co/storage/v1/object/upload/sign/...",
  "expires_at": "2026-10-27T03:10:00Z"
}
```

* 許可する形式とサイズの上限をGoで確認する（値は未決。案：画像はWebPで1MB、音声はOpus）。範囲外は400 `invalid_request`。
* `path` は非公開バケット `drops` 内のパスで、`<user_id>/<uuid>.<拡張子>` の形にする（[db.md](../../db.md#storageバケット-drops)）。`POST /v1/drops` では自分のフォルダのファイルしか使えないようにする。
* ブラウザは受け取ったURLに、圧縮済みのファイルを直接アップロードする。
* `upload_url` は秘密情報として扱い、ログに出さない（[logging-and-errors.md](../../logging-and-errors.md)）。

---

## 未決事項

- [ ] 画像・音声の形式とサイズの上限
- [ ] アップロードしたのに投稿されなかったファイルの掃除
- [x] Storageのパスの命名規則（DB-10。`<user_id>/<uuid>.<拡張子>`）
