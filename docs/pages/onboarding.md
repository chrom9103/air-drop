# 初回の画面（A1〜A4）

ログイン前と、初回ログイン直後に `/` で表示する画面です。すべてMVPに入ります。

---

## A1 ようこそ

### 概要
コンセプトを3枚で説明します（置く・拾う・O2）。「相模原キャンパス限定」を最初に伝えます。

### 操作
1. 3枚の説明をめくる。
2. 最後にA2（ログイン）へ進む。

---

## A2 ログイン

### 概要
「Discordでログイン」ボタンのみを置きます。ログイン方法はSupabase AuthのDiscordログインだけで、利用者の制限はありません。

### 操作
1. 「Discordでログイン」ボタンを押すと、Supabase AuthのDiscord OAuthを始める。
2. 認証後、Supabaseが `/auth/callback` に戻し、セッションを作って `/` へ戻る（[auth/callback.md](./auth/callback.md)）。

### 仕様API
なし（supabase-jsがSupabaseを直接呼ぶ）

---

## A3 位置情報の許可

### 概要
ブラウザの位置情報のダイアログを出す前に、使い道を説明します。いきなり出すと拒否されやすいためです。

### 主要要件
- 説明を読んでから、利用者の操作でブラウザのダイアログを出す。
- 拒否されたときは、ブラウザの設定から許可し直す手順を案内する（[states.md](./states.md)）。
- スマホの位置情報はHTTPSでないと使えない。

---

## A4 同意とニックネーム

### 概要
ガイドライン（特定の人を指す投稿の禁止、通報されたときの扱い）への同意と、ニックネームの設定を行います。ニックネームはD3で後から変更できます。

### 主要要件
- ガイドラインの文面はCON-01で確定した `frontend/src/lib/guidelines/index.ts` を使い、`/guidelines` と共通にする（[guidelines/index.md](./guidelines/index.md)）。
- ニックネームは前後の空白を除いて1〜20字（文字数は未決）。他の人と同じ名前も使える。
- Dropごとにハンドルネームを使えることを案内する（同じニックネームのDropから行動が推測されるのを避けるため）。
- `guidelines_agreed` が `false`、または `nickname` が `null` のあいだは、A4を表示する。
- APIから403 `guidelines_required` または `nickname_required` が返ったときも、A4を表示する。

### 操作
同じ画面で、ガイドラインの同意とニックネームを行う（1画面にまとめた。「はじめる」は両方そろうまで押せず、押せない理由をボタンの下に出す）。
1. ガイドラインを読み、同意にチェックを入れる。
2. ニックネームを入力する。
3. 「はじめる」を押す → 同意が未送信なら `POST /v1/me/guidelines-agreement`、そのあと `PATCH /v1/me`
4. B1（地図）へ進む。

### 仕様API
- `POST /v1/me/guidelines-agreement`（[api/v1/me.md](../api/v1/me.md#post-v1meguidelines-agreement)）
- `PATCH /v1/me`（[api/v1/me.md](../api/v1/me.md#patch-v1me)）

### 関連DB
- `profiles.guidelines_agreed_at`、`profiles.nickname`

---

## 未決事項

- [ ] ニックネームの文字数、使えない言葉の扱い（案：1〜20字、重複は許す）
