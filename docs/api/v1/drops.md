# Drop API 仕様 (`/v1/drops`)

本ドキュメントは、Dropを置く・拾う・読む・O2を送る・通報する・削除するための API 仕様です。
位置を受け取るエンドポイント（置く・拾う・O2を送る）は、すべて「位置の確認」（誤差の上限、キャンパスの範囲、移動速度）を先に通します（[db.md](../../db.md#41-位置の確認共通go側)）。後の判定で断ったときは、位置の確認で記録した位置も取り消します。

---

## POST `/v1/drops`

Dropを置きます（C1→C2）。

* **認可レベル**: `Poster`、`Active`（ニックネームが設定済みで、投稿停止中でない）

### リクエストボディ
```json
{
  "position": { "lat": 35.5600, "lng": 139.4000, "accuracy_m": 12.0 },
  "handle_name": "昼寝したい人",
  "body_text": "中庭のベンチ、日当たり最高",
  "image_path": "6f1c.../a3b9....webp",
  "audio_path": null,
  "audio_duration_ms": null
}
```

| フィールド | 型 | 必須 | 説明 |
| :--- | :--- | :---: | :--- |
| `position` | object | ○ | 現在地 |
| `handle_name` | string \| null | × | ハンドルネーム。ニックネームと同じ文字数の制限 |
| `body_text` | string \| null | △ | 140字以内 |
| `image_path` | string \| null | △ | `POST /v1/uploads` で受け取った、自分のフォルダのパス |
| `audio_path` | string \| null | △ | 同上 |
| `audio_duration_ms` | integer \| null | — | 1以上15000以下。`audio_path` があるときは必須 |

△：`body_text`・`image_path`・`audio_path` のうち、少なくとも1つは必須。

### レスポンス (201 Created)
```json
{ "id": "0b7e...", "expires_at": "2026-10-28T03:00:00Z" }
```

* 位置の確認を通したあと、`location` には送られてきた位置を、`display_location` にはぼかした位置を保存する。
* ハンドルネームの入力があればそれを、なければ投稿時点のニックネームを `display_name` として保存する。
* 寿命は投稿時から24時間。トリガーで `drop_markers` に追加され、Realtimeで地図に届く。

---

## POST `/v1/drops/{id}/catch`

Dropを拾います（B3→B4）。成功すると中身を返します。

* **認可レベル**: `Agreed`

### リクエストボディ
```json
{ "position": { "lat": 35.5600, "lng": 139.4000, "accuracy_m": 22.0 } }
```

### レスポンス (200 OK)
`GET /v1/drops/{id}` と同じ形です。

* Dropとの距離が `25m ＋ 誤差` 以内でなければ422 `out_of_range`。範囲外のDropは拾えない。
* 位置の確認と拾う処理は1トランザクションで行う。`out_of_range` で断ったときはロールバックし、位置の確認で記録した位置も取り消す。
* 拾った記録（`catches`）を書き込む。すでに拾ったDropをもう一度拾っても、結果は変わらない。
* 自分のDropも拾える（中身を返し、`is_mine` は `true`）。ただし `catches` には書き込まず、D2（拾ったDrop）には載せない。地図の光の粒には投稿者の情報がなく、自分の粒を見分けられないため断らない。自分のDropはD1と `GET /v1/drops/{id}` でいつでも読める。
* 寿命が尽きた・非表示・存在しないDropは404 `not_found`（区別しない）。

---

## GET `/v1/drops/{id}`

拾ったDropか自分のDropの中身を読みます（B4。D1・D2から）。

* **認可レベル**: `Agreed`

### レスポンス (200 OK)
```json
{
  "id": "0b7e...",
  "body_text": "中庭のベンチ、日当たり最高",
  "image_url": "https://<プロジェクト>.supabase.co/storage/v1/object/sign/...",
  "audio_url": null,
  "audio_duration_ms": null,
  "expires_at": "2026-10-28T03:00:00Z",
  "display_name": "昼寝したい人",
  "is_mine": false,
  "is_reported": false
}
```

* 投稿者のID、正確な位置、作成日時、O2の回数は返さない。名前は投稿時の表示名（`display_name`）だけを返す。
* `is_mine` は自分のDropかどうか。B4で「通報」を隠し、D1の削除ボタンを出すのに使う。
* `is_reported` は、自分がそのDropを通報済みかどうか（通報への対応の状態は問わない。同じ人は2回通報できないため）。B4で通報の旗を塗りにして押せなくするのに使う（FE-19）。
* 拾っていない他人のDropは404 `not_found`（存在も明かさない）。寿命が尽きた・非表示になったDropも同じ404。非表示になった自分のDropも、投稿者本人に404を返す（中身を見せない）。
* 署名付きURLの期限が切れたら、このエンドポイントを呼び直して新しいURLをもらう。

---

## POST `/v1/drops/{id}/o2`

O2を送ります（B4、D1、D2）。

* **認可レベル**: `Active`

### リクエストボディ
```json
{ "position": { "lat": 35.5600, "lng": 139.4000, "accuracy_m": 15.0 } }
```

### レスポンス (200 OK)
```json
{
  "expires_at": "2026-10-28T06:00:00Z",
  "o2": { "ready": false, "ready_at": "2026-10-27T04:00:00Z" }
}
```

* 延びた後の寿命と、タンクの新しい状態を返す。
* タンクが満タンでなければ409 `tank_not_full`。25m（＋誤差）より遠ければ422 `out_of_range`。
* 寿命を＋3時間する。残り7日を超えた分は切り捨てる。自分のDropにも送れる。
* 送れるのは、拾った他人のDropと自分のDropだけ。拾っていない他人のDropは404 `not_found`（存在も明かさない。`GET /v1/drops/{id}` と同じ）。O2を送っても、拾った記録は作らない。
* タンクの行ロックと7日の上限を含めて、1トランザクションで行う（[db.md](../../db.md#43-o2を送る1トランザクション)）。
* 光の粒の大きさは、Realtimeで届く `drop_markers` の更新で変わる。

---

## POST `/v1/drops/{id}/reports`

Dropを通報します（B4）。

* **認可レベル**: `Active`

### リクエストボディ
```json
{ "reason": "targets_person", "detail": "特定の人の服装を書いている" }
```

| フィールド | 型 | 必須 | 説明 |
| :--- | :--- | :---: | :--- |
| `reason` | string | ○ | 理由の選択肢：`targets_person`・`personal_info`・`inappropriate_content`・`copyright_violation`・`spam`・`other`（DEC-07） |
| `detail` | string | × | 任意の補足。500字以内 |

* **レスポンス**: 未定（仮で `204 No Content`。本文なし。API-08-0）
* 拾ったDropだけを通報できる。拾っていない・存在しない・寿命が尽きた・非表示のDropは404 `not_found`（区別しない。推定）。
* 自分のDropは通報できない（拾った記録がないので、上と同じ404。#177 で決めた）。消したいときは `DELETE /v1/drops/{id}` を使う。
* `detail` が空、または空白だけなら、補足なし（`null`）として受け付ける（#177 で決めた）。空白以外を含むときは、前後の空白も送られたまま保存する。
* 同じ人が同じDropを何度も通報することはできない（`reports` の一意制約）。2回目は409 `already_reported`。
* 異なる利用者からの未対応（`status = 'open'`）の通報が3件に達したDropは、自動で非表示（`status = 'hidden'`）にする（DEC-07）。

---

## DELETE `/v1/drops/{id}`

自分のDropを削除します（D1）。

* **認可レベル**: `Agreed`
* **リクエストボディ**: なし
* **レスポンス**: 未定（仮で `204 No Content`。本文なし。API-06-0）

* 消せるのは、表示中で寿命が残っている自分のDropだけ。他人のDrop、非表示になった自分のDrop、寿命が尽きた（まだ消えていない）自分のDropは403 `forbidden`。存在しないDropは404 `not_found`（[README.md](../README.md#5-エラーコードと画面表示)）。
* 削除すると、`drop_markers`・`catches`・`o2_events`・`reports` の行は連鎖で消え、画像と音声のパスが `storage_cleanup` に残る。

---

## 未決事項

- [x] 拾っていないDropにも、地図から直接O2を送れるか（送れない。拾った他人のDropと自分のDropだけで、拾っていない他人のDropは404）
- [x] 自分のDropが非表示になったとき、`GET /v1/drops/{id}` で投稿者本人には中身を見せるか（見せない。本人にも404。`GET /v1/me/drops` も非表示のDropを返さない）
- [x] 通報の理由の選択肢と、自動で非表示にする件数（6種類の理由コードと未対応通報3件に確定。DEC-07）
