import { createClient } from "../supabase/client";

// Discord でログインしていることを示す名前を、Supabase の利用者情報（JWT の user_metadata）から読む（D3）。
// Supabase の Discord ログインは、Discord の表示名を custom_claims.global_name に、ユーザー名を full_name に入れる
// （推定。Supabase Auth の Discord の実装から読んだもので、実際の利用者のデータでは確かめていない）。
// 表示名を優先し、なければユーザー名。どちらもなければ null（画面は名前を出さずに「Discordでログイン中」とだけ出す）。
// 名前は個人情報なので、console に出さない。
export function discordName(metadata: unknown): string | null {
  if (!isRecord(metadata)) return null;
  const custom = metadata.custom_claims;
  const globalName = isRecord(custom) ? text(custom.global_name) : null;
  return globalName ?? text(metadata.full_name);
}

// この端末のセッションから、Discord の名前を読む。読めなければ null（例外は投げない）。
// API を通さずに読めるので、GET /v1/me を変えずに済む。
export async function readDiscordName(): Promise<string | null> {
  try {
    const { data } = await createClient().auth.getClaims();
    return discordName(data?.claims.user_metadata);
  } catch {
    return null;
  }
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null;
}

// 空白だけの名前は、ないものとして扱う。
function text(value: unknown): string | null {
  if (typeof value !== "string") return null;
  const trimmed = value.trim();
  return trimmed === "" ? null : trimmed;
}
