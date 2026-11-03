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
