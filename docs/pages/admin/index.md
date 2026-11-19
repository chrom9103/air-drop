# 管理画面（`/admin`）

運営専用の画面です。middlewareで `/admin` を丸ごと保護し、一般利用者向けのコードと分けます。

---

## F1 通報一覧

### 概要
通報されたDropの中身と理由を表示し、非表示にするか問題なしとするかを選びます。MVPに入ります。

### 主要要件
- `profiles.role = 'admin'` の利用者だけが使える。それ以外はAPIが403 `forbidden` を返す。
- 通報ごとに、理由・補足・通報日時と、Dropの中身・表示名・状態・通報件数を表示する。
- 「非表示」を選ぶと、Dropを非表示にし、同じDropへの未対応の通報をまとめて対応済みにする。
- 通報がなくても、運営がDropを削除できる（古い情報が残り続けるのを防ぐため）。

### 仕様API
- `GET /v1/admin/reports`、`POST /v1/admin/reports/{id}/resolve`、`DELETE /v1/admin/drops/{id}`（[api/v1/admin.md](../../api/v1/admin.md)）

### 関連DB
- `reports`、`drops`

---

## F2 ユーザー対応（第2段階）

### 概要
投稿の停止などを行います。第2段階で追加し、MVPには入りません。

### 主要要件
- 投稿停止中の利用者は、置く・O2を送る・通報ができない（403 `suspended`）。
- `POST /v1/admin/users/{id}/suspend` を第2段階で追加する。

### 関連DB
- `profiles.suspended_at`

---

## 未決事項

- [x] 通報の理由の選択肢と、自動で非表示にする件数（6種類の理由コードと未対応通報3件に確定。DEC-07）
