import { NextResponse, type NextRequest } from "next/server";
import { createClient } from "@/lib/supabase/server";

// 仮の値。認証に失敗したときの戻り先で、文言の出し方は FE-05 以降で決める。
const FAILURE_PATH = "/?auth=error";

// 戻り先の組み立てには NEXT_PUBLIC_SITE_URL を使う。コンテナの中では request.url が 0.0.0.0:3000 になるため。設定がなければリクエストの URL を使う。
function redirectTo(request: NextRequest, path: string) {
  return NextResponse.redirect(
    new URL(path, process.env.NEXT_PUBLIC_SITE_URL ?? request.url),
  );
}

// Discord ログイン後に Supabase が戻ってくる。画面は持たず、認証コードをセッションに交換して / へ戻す。
export async function GET(request: NextRequest) {
  const code = request.nextUrl.searchParams.get("code");
  if (!code) {
    return redirectTo(request, FAILURE_PATH);
  }

  const supabase = await createClient();
  const { error } = await supabase.auth.exchangeCodeForSession(code);
  if (error) {
    return redirectTo(request, FAILURE_PATH);
  }

  return redirectTo(request, "/");
}
