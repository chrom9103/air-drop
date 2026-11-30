import { createServerClient } from "@supabase/ssr";
import { NextResponse, type NextRequest } from "next/server";
import { getSupabaseEnv } from "./env";

// 管理画面（F1）のパス。この下は運営（profiles.role = 'admin'）だけが開ける（docs/pages/admin/index.md）。
const ADMIN_PATH = "/admin";

export function isAdminPath(pathname: string): boolean {
  return pathname === ADMIN_PATH || pathname.startsWith(`${ADMIN_PATH}/`);
}

// リクエストごとにセッションを更新し、更新された Cookie を付けたレスポンスを返す。
// ページの出し分け（A1〜A4 など）はしない。
// ただし /admin の下は、運営でなければ（ログインしていないときも）中身を返さずにアプリの地図（/）へ戻す。
// API も運営でなければ 403 forbidden を返すので、ここは画面を一瞬も出さないための守り。
export async function updateSession(request: NextRequest) {
  const { url, publishableKey } = getSupabaseEnv();
  let response = NextResponse.next({ request });

  const supabase = createServerClient(url, publishableKey, {
    cookies: {
      getAll() {
        return request.cookies.getAll();
      },
      setAll(cookiesToSet) {
        for (const { name, value } of cookiesToSet) {
          request.cookies.set(name, value);
        }
        response = NextResponse.next({ request });
        for (const { name, value, options } of cookiesToSet) {
          response.cookies.set(name, value, options);
        }
      },
    },
  });

  // getClaims は JWT を検証する。この行と createServerClient の間に他の処理を挟まないこと。
  const { data } = await supabase.auth.getClaims();

  if (!isAdminPath(request.nextUrl.pathname)) {
    return response;
  }

  const userId = data?.claims.sub;
  let isAdmin = false;
  if (typeof userId === "string") {
    // RLS（profiles_select_own）で、本人の行だけが読める。読めなければ運営ではないものとして扱う。
    const { data: profile } = await supabase
      .from("profiles")
      .select("role")
      .eq("id", userId)
      .maybeSingle();
    isAdmin = profile?.role === "admin";
  }
  if (isAdmin) {
    return response;
  }

  // 更新された Cookie は、戻す先でも使えるように付け直す。
  const redirect = NextResponse.redirect(new URL("/", request.url));
  for (const cookie of response.cookies.getAll()) {
    redirect.cookies.set(cookie);
  }
  return redirect;
}
