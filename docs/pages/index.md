## 概要

ルートページ（`/`）はアプリ本体です。ログイン前はA1〜A4（初回の画面）、ログイン後は地図（B1）を表示し、それ以外の画面は地図の上に重ねるシートやモーダルで出します。

## 主要要件

- ログインの状態と `GET /v1/me` の結果で、表示する画面を決める。
  - 未ログイン：A1 → A2（[onboarding.md](./onboarding.md)）
  - ログイン済み、位置情報が未許可：A3
  - ログイン済み、`guidelines_agreed` が `false` または `nickname` が `null`：A4
  - それ以外：B1（[map.md](./map.md)）
- 地図はどの状態でも見られるようにし、できない操作とその理由だけを示す（[states.md](./states.md)）。
- シートを開くときにクエリを変え、Androidの戻るボタンやスワイプでシートだけを閉じられるようにする。

## クエリパラメータ

値の形は例です（FE-04で決める）。

| パラメータ | 例 | 開く画面 |
| :--- | :--- | :--- |
| `drop` | `/?drop=<id>` | B2〜B4（Dropのプレビュー・拾う・中身） |
| `sheet` | `/?sheet=picked` | D2など、地図の上に重ねるシート |

- クエリは戻るボタンのためだけに使う。別の端末で同じURLを開いても、Dropの中身は見られない（共有リンクは作らない）。

## 含まれる画面

| 画面 | 仕様書 |
| :--- | :--- |
| A1〜A4 初回の画面 | [onboarding.md](./onboarding.md) |
| B1〜B4 地図・拾う | [map.md](./map.md) |
| C1、C2 投稿 | [post.md](./post.md) |
| D1〜D3 一覧・設定 | [lists.md](./lists.md) |
| E 状態の表示 | [states.md](./states.md) |

## 仕様API

- `GET /v1/me`（[api/v1/me.md](../api/v1/me.md#get-v1me)）：起動時に呼び、表示する画面とO2タンクの状態を決める。

## 関連DB

- Supabase `auth`（セッション管理）
- `profiles`（[db.md](../db.md#profiles利用者)）
