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

// この端末のセッションだけを消す（Supabase の Auth サーバーには問い合わせない）。
// API が 401 unauthorized を返したときに、ログイン画面へ戻す前に呼ぶ。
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
