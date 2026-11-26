# 管理 API 仕様 (`/v1/admin`)

本ドキュメントは、運営が通報に対応し、Dropを削除するための API 仕様です（F1）。
`profiles.role = 'admin'` の利用者だけが使えます。それ以外は403 `forbidden` を返します。

---

## GET `/v1/admin/reports`

通報の一覧を取得します。

* **認可レベル**: `Admin`
* **クエリパラメータ**:
  | パラメータ | 型 | 必須 | 説明 |
  | :--- | :--- | :---: | :--- |
  | `status` | string | × | `open`、`dismissed`、`actioned`。省略したときの扱いは未定（すべての状態を返すと推定。API-09-1 で決める） |

### レスポンス (200 OK)
```json
// GET /v1/admin/reports?status=open
{
  "items": [
    {
      "id": 42,
      "reason": "targets_person",
      "detail": "特定の人の服装を書いている",
      "created_at": "2026-10-27T02:00:00Z",
      "drop": { "id": "0b7e...", "display_name": "昼寝したい人", "body_text": "...", "image_url": null, "audio_url": null, "status": "active", "report_count": 3 }
    }
  ]
}
```

* `drop` は通報された Drop。投稿者の ID と正確な位置は含めない。`status` は `active`・`hidden`。
* `reason` の値は DEC-07 で確定した6種類（`targets_person`・`personal_info`・`inappropriate_content`・`copyright_violation`・`spam`・`other`）。

---

## POST `/v1/admin/reports/{id}/resolve`

通報に対応します（問題なし／非表示）。

* **認可レベル**: `Admin`

### リクエストボディ
```json
{ "action": "hide" }
```

* `action` の値: `"hide"`, `"dismiss"`
* `hide` でDropを非表示にし、同じDropへの未対応の通報をまとめて `actioned` にする。
* `reviewed_by` と `reviewed_at` に、対応した運営メンバーと時刻を記録する。
* **レスポンス**: 未定（仮で 204 No Content。本文なし。API-09-0）
* **エラー**: `action` がない・選択肢にない、通報の ID が整数でない → 400 `invalid_request`。存在しない通報 → 404 `not_found`（推定）

---

## DELETE `/v1/admin/drops/{id}`

通報がなくてもDropを削除します。

* **認可レベル**: `Admin`
* **リクエストボディ**: なし
* **レスポンス**: 未定（仮で 204 No Content。本文なし。API-09-0）
* **エラー**: Drop の ID が UUID でない → 400 `invalid_request`。存在しない Drop → 404 `not_found`（推定）

---

## POST `/v1/admin/users/{id}/suspend`（第2段階）

F2（投稿停止）用。第2段階で追加します。

---

## 未決事項

- [x] 通報の理由の選択肢と、自動で非表示にする件数（6種類の理由コードと未対応通報3件に確定。DEC-07）
- [ ] 非表示のDropも期限切れで削除してよいか（通報の記録も連鎖で消える）
