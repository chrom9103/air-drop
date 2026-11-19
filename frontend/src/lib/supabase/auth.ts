import { createClient } from "./client";

// Discord でログインを始める。認証後、Supabase は /auth/callback に戻す。
export async function signInWithDiscord() {
  const siteUrl = process.env.NEXT_PUBLIC_SITE_URL;
  if (!siteUrl) {
    throw new Error("NEXT_PUBLIC_SITE_URL を設定してください");
  }

  const supabase = createClient();
  const { error } = await supabase.auth.signInWithOAuth({
    provider: "discord",
    options: {
      redirectTo: new URL("/auth/callback", siteUrl).toString(),
    },
  });

  return error;
}

// この端末のセッションだけを消す（scope: local。ほかの端末のセッションは残す）。
// API が 401 unauthorized を返したときに呼ぶ。
// supabase-js は、消す前に Auth サーバーへ /logout を送る（トークンが切れていれば、先に更新も試みる）。
// この通信には期限がないので、呼ぶ側は終わるのを待たずに画面を進める（lib/onboarding/leave.ts）。
// 手元では有効に見える JWT が残ったままだと、再読み込みで getClaims() がログイン済みと判定し、
// A4 で再び 401 になってログインと行き来し続けるため（例：auth.users の行が消えた）。
// 失敗しても例外は投げない（ログイン画面へ戻すのを止めないため）。
export async function signOutLocally(): Promise<void> {
  try {
    await createClient().auth.signOut({ scope: "local" });
  } catch {
    // 消せなくても、ログイン画面へは戻す
  }
}
