# 自分 API 仕様 (`/v1/me`)

本ドキュメントは、自分の状態の取得、ガイドラインへの同意、ニックネームの設定、アカウント削除、自分のDrop・拾ったDropの一覧に関する API 仕様です。

---

## GET `/v1/me`

自分の状態（O2タンク、ガイドラインへの同意、ニックネーム、権限）を取得します。起動時とB1で呼びます。

* **認可レベル**: `Authenticated`（ガイドラインに未同意でも使える）
* **リクエストヘッダー**:
  ```http
  Authorization: Bearer <SUPABASE_ACCESS_TOKEN>
  ```
* **リクエストボディ**: なし

### レスポンス (200 OK)
```json
{
  "role": "user",
  "nickname": "あおぞら",
  "guidelines_agreed": true,
  "suspended": false,
  "o2": { "ready": false, "ready_at": "2026-10-27T03:40:00Z" }
}
```

* `role` の値: `"user"`, `"admin"`
* `o2.ready_at` はタンクが満タンになる時刻。満タンなら `null`。フロントはこの時刻から水位を計算し、アニメーションさせる。
* `guidelines_agreed` が `false` ならA4を表示する。`nickname` が `null`（未設定）のときも同じ。
* `profiles` に行がなければ、認証ミドルウェアが作成する（作成直後は満タン、ニックネームは未設定）。

---

## POST `/v1/me/guidelines-agreement`

ガイドラインに同意します（A4）。`profiles.guidelines_agreed_at` に同意した時刻を入れます。

* **認可レベル**: `Authenticated`（ガイドラインに未同意でも使える）
* **リクエストボディ**: なし
* **レスポンス**: 未定

---

## PATCH `/v1/me`

ニックネームを設定・変更します（A4とD3）。

* **認可レベル**: `Agreed`

### リクエストボディ
```json
{ "nickname": "あおぞら" }
```

### レスポンス (200 OK)
`GET /v1/me` と同じ形です。

* 前後の空白を除いて1〜16字で、他の人と同じ名前も使える。範囲外は400 `invalid_request`。
* 変更しても、過去のDropの表示名（`drops.display_name`）は変わらない。

---

## DELETE `/v1/me`

アカウントを削除します（D3）。Supabaseの管理APIで利用者（`auth.users`）を削除し、連鎖削除でその人のデータをすべて消します。画像・音声のファイルも消します。

* **認可レベル**: `Authenticated`（ガイドラインに未同意の利用者も退会できる。API-10-1）
* **リクエストボディ**: なし
* **レスポンス**: `204 No Content`（本文なし）
* Supabaseの管理APIが「利用者がいない」（すでに消えている）と返したときは404 `not_found`（別の端末から同時に退会したときなど）。
* 画像・音声のファイルは、Dropの削除のトリガーが削除待ち（`storage_cleanup`）に入れ、ファイル掃除（[internal.md](./internal.md)）が後で消す。Dropに付けなかったファイルは残る（[uploads.md](./uploads.md#未決事項)の未決事項）。

---

## GET `/v1/me/drops`

自分のDropの一覧を取得します（D1）。

* **認可レベル**: `Agreed`
* **クエリパラメータ**:
  | パラメータ | 型 | 必須 | 説明 |
  | :--- | :--- | :---: | :--- |
  | `lat` | number | × | 現在地の緯度。`in_range` を判定するときに渡す |
  | `lng` | number | × | 現在地の経度 |
  | `accuracy_m` | number | × | 位置の誤差（m） |

### レスポンス (200 OK)
`GET /v1/me/catches` と同じ形です（項目は `DropListItem`）。

* 自分が置いたDropのうち、表示中で寿命が残っているものだけを、残り寿命が短い順に返す。
* 非表示になったDropは返さない（D1 に出さない。[pages/lists.md](../../pages/lists.md#d1-自分のdrop)、#225）。そのため `status` の項目は持たない。

---

## GET `/v1/me/catches`

拾ったDropの一覧を取得します（D2）。

* **認可レベル**: `Agreed`
* **クエリパラメータ**: `GET /v1/me/drops` と同じ

### レスポンス (200 OK)
```json
// GET /v1/me/catches?lat=35.5600&lng=139.4000&accuracy_m=20
{
  "items": [
    {
      "id": "0b7e...",
      "expires_at": "2026-10-27T05:00:00Z",
      "display_name": "昼寝したい人",
      "preview": { "text": "中庭のベンチ、日当たり最高", "has_image": true, "has_audio": false },
      "display_position": { "lat": 35.5601, "lng": 139.4002 },
      "in_range": true
    }
  ]
}
```

* 表示中で寿命が残っているものだけを、残り寿命が短い順に返す。拾った後に非表示になったDropは返さない。
* `in_range` は、クエリで位置を渡したときだけ `true` か `false` になる（渡さなければ `null`）。正確な位置は返さず、距離の判定だけを返す。
* クエリの位置は `in_range` の判定にだけ使う。位置の確認（誤差の上限、キャンパスの範囲、移動速度）は通さず、`user_last_positions` も更新しない（[db.md](../../db.md#41-位置の確認共通go側)）。
* `display_position` は「地図上の位置へ飛ぶ」ために使う（ぼかした位置）。
