# 管理 API 仕様 (`/v1/admin`)

本ドキュメントは、運営が通報に対応し、Dropを削除するための API 仕様です（F1）。
`profiles.role = 'admin'` の利用者だけが使えます。それ以外は403 `forbidden` を返します。`/v1/admin/` の下のすべての操作に管理者の条件が付いていて、一般の利用者を403で断ることは、CI の `backend/internal/server/admin_only_test.go` で確かめます（QA-03）。

---

## GET `/v1/admin/reports`

通報の一覧を取得します。

- **認可レベル**: `Admin`
- **クエリパラメータ**:
  | パラメータ | 型     | 必須 | 説明                                                            |
  | :--------- | :----- | :--: | :-------------------------------------------------------------- |
  | `status`   | string |  ×   | `open`、`dismissed`、`actioned`。省略したら、すべての状態を返す |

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
      "drop": {
        "id": "0b7e...",
        "display_name": "昼寝したい人",
        "body_text": "...",
        "image_url": null,
        "audio_url": null,
        "status": "active",
        "report_count": 3
      }
    }
  ]
}
```

- 通報された時刻（`created_at`）の新しい順に並べる。非表示のDropも寿命が尽きれば定期の削除で消え、その通報も連鎖で消えるので、一覧から無くなる。件数の上限は設けない（期限切れの Drop と一緒に通報も消えるため、多くならない見込み）。
- `drop` は通報された Drop。投稿者の ID と正確な位置は含めない。`status` は `active`・`hidden`。
- `drop.report_count` は、その Drop への未対応（`open`）の通報の数（自動で非表示にするしきい値と同じ数え方）。
- `reason` の値は DEC-07 で確定した6種類（`targets_person`・`personal_info`・`inappropriate_content`・`copyright_violation`・`spam`・`other`）。

---

## POST `/v1/admin/reports/{id}/resolve`

通報に対応します（問題なし／非表示）。

- **認可レベル**: `Admin`

### リクエストボディ

```json
{ "action": "hide" }
```

- `action` の値: `"hide"`, `"dismiss"`
- `hide` でDropを非表示にし、同じDropへの未対応の通報をまとめて `actioned` にする。Drop がすでに非表示（通報で自動で非表示になったもの）でも受け付け、`hidden_at` は最初の時刻のまま残す。
- `dismiss` でその通報を `dismissed`（問題なし）にする。Drop が表示中なら、表示したまま。
- Drop が非表示のときに `dismiss` したら、同じ Drop への未対応の通報もまとめて `dismissed` にし、Drop を表示に戻す（`status` を `active`、`hidden_at` を null）。寿命は延ばさず、寿命が尽きていれば戻さない（定期の削除で消える）。光の粒は同期トリガーが作り直す（DB-13）。
- `reviewed_by` と `reviewed_at` に、対応した運営メンバーと時刻を記録する。
- **レスポンス**: 204 No Content（本文なし）
- **エラー**: `action` がない・選択肢にない、通報の ID が整数でない → 400 `invalid_request`。存在しない通報 → 404 `not_found`。対応済み（`dismissed`・`actioned`）の通報 → 409 `already_resolved`（何も変えない）

---

## DELETE `/v1/admin/drops/{id}`

通報がなくてもDropを削除します。非表示のもの、寿命が尽きて定期の削除を待っているものも削除します。

- **認可レベル**: `Admin`
- **リクエストボディ**: なし
- **レスポンス**: 204 No Content（本文なし）
- **エラー**: Drop の ID が UUID でない → 400 `invalid_request`。存在しない Drop（行がない）→ 404 `not_found`

---

## POST `/v1/admin/users/{id}/suspend`（第2段階）

F2（投稿停止）用。第2段階で追加します。

---

## 未決事項

- [x] 通報の理由の選択肢と、自動で非表示にする件数（6種類の理由コードと未対応通報3件に確定。DEC-07）
- [x] 非表示のDropも期限切れで削除してよいか（削除してよい。通報の記録も連鎖で消え、次に一覧を読むと無くなる。デザインキャンバス「F1 は案A に決定」。[db.md §4.5](../../db.md#45-期限切れの削除)）
