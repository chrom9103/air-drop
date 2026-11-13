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

地図の上に重ねる画面を、次の 3 つのキーで表します（FE-04 で決定）。下の表の上ほど下の層で、上の層は下の層より手前に出ます。

| パラメータ | 値 | 開く画面 |
| :--- | :--- | :--- |
| `sheet` | `post`・`mine`・`picked`・`settings` | C1・D1・D2・D3 |
| `drop` | DropのID（uuid） | B2〜B4（Dropのプレビュー・拾う・中身） |
| `confirm` | `delete` | 削除の確認（D1）のモーダル |

| 例 | 表示 |
| :--- | :--- |
| `/?sheet=mine` | D1 |
| `/?drop=<id>` | 地図から開いた B2〜B4 |
| `/?sheet=mine&drop=<id>` | D1 の上に B4 |
| `/?sheet=mine&drop=<id>&confirm=delete` | D1 の上の B4 の上に、削除の確認 |

- 開くときに履歴を積むので、戻るボタンで上の層から 1 つずつ閉じる。閉じるボタンも戻るボタンと同じく履歴を戻る。
- ある層を開くと、それより上の層は閉じる。ある層を閉じると、それより上の層も閉じる。
- モーダル（`confirm`）も履歴に積み、戻るボタンで閉じられるようにする。ただし、リロードやURLを直接開いたときはモーダルを開き直さず、クエリから取り除く（削除の確認などが不意に出ないようにするため）。
- シートやモーダルは、必ず `useOverlay`（`frontend/src/hooks/use-overlay.ts`）から開閉する。`router.push`・`router.replace`・`<Link>` でこれらのクエリを変えない（Next.js が `history.state` を作り直し、閉じるときに戻る先がわからなくなるため）。
- 知らない値や、形の合わない値（uuid でない `drop` など）は無視する。
- URLを直接開いたときなど、アプリで積んだ履歴がないときに閉じる場合は、戻らずにクエリを置き換える（アプリの外に戻らないようにするため）。
- 値を足すときは、`frontend/src/lib/overlay/query.ts` の一覧とこの表を同じPRで更新する。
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
