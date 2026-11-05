import { createBrowserClient } from "@supabase/ssr";
import { getSupabaseEnv } from "./env";

// ブラウザ用の Supabase クライアント。セッションは Cookie に保存する。
export function createClient() {
  const { url, publishableKey } = getSupabaseEnv();
  return createBrowserClient(url, publishableKey);
}
