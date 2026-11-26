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

* 許可する形式とサイズの上限をGoで確認する（DEC-08）。範囲外は400 `invalid_request`。

  | `kind` | `content_type` | 拡張子 | `size_bytes` の上限 |
  | :--- | :--- | :--- | :--- |
  | `image` | `image/webp`（優先）、`image/jpeg`（WebPを書き出せないブラウザ用） | `.webp`、`.jpg` | 1 MB（1,048,576） |
  | `audio` | `audio/webm`（Opus。優先）、`audio/mp4`（AAC。WebMで録音できないブラウザ用） | `.webm`、`.m4a` | 512 KB（524,288） |

  * `content_type` は、`;codecs=opus` などのパラメーターを除いた形式で比べる（`MediaRecorder` の `Blob.type` にはパラメーターが付くため）。
  * `kind` と `content_type` の組み合わせが表にないものは400にする。拡張子は `content_type` から決める。
  * 上限は画質の上限ではなく、ブラウザでの圧縮が抜けて元のファイル（数MB）が届くのを防ぐための値。目標のサイズ（画像は150KB前後、音声は約60KB）より大きく取っている。
  * `size_bytes` はブラウザの申告値なので、実際に置かれたファイルの大きさは保証しない。音声の長さはサイズでは確かめず、`POST /v1/drops` の `audio_duration_ms`（15000以下）で確認する。
* `path` は非公開バケット `drops` 内のパスで、`<user_id>/<uuid>.<拡張子>` の形にする（[db.md](../../db.md#storageバケット-drops)）。`POST /v1/drops` では自分のフォルダのファイルしか使えないようにする。
* ブラウザは受け取ったURLに、圧縮済みのファイルを直接アップロードする。
* `upload_url` は秘密情報として扱い、ログに出さない（[logging-and-errors.md](../../logging-and-errors.md)）。

---

## 未決事項

- [x] 画像・音声の形式とサイズの上限（DEC-08。上の表）
- [ ] バケット `drops` にも同じ上限（サイズと形式）を設定するか（署名付きURLでのアップロードにもバケットの制限が効くかを、開発用Supabaseで確かめてから決める）
- [ ] アップロードしたのに投稿されなかったファイルの掃除（退会した人のフォルダに残ったファイルも含む。退会（`DELETE /v1/me`）で消えるのは、Dropに付けたファイルだけ。API-10-1）
- [x] Storageのパスの命名規則（DB-10。`<user_id>/<uuid>.<拡張子>`）
