## 概要

`/auth/callback` は、DiscordでログインしたあとにSupabaseが戻ってくる先です。**必須**のURLですが、画面は持ちません。

## 主要要件

- 認証コードをセッションに交換し、すぐ `/` へ戻す。
- AuthWebAppの `auth/callback` と同じ仕組みで、middlewareとあわせてほぼそのまま流用する（FE-01）。

## 仕様API

なし（`@supabase/ssr` でセッションを作る）

## 関連DB

- Supabase `auth`（セッション管理）
