// 管理画面（F1、FE-20）の通信（docs/api/v1/admin.md）。
// Orval が生成した関数を呼び、画面で扱いやすい形（成功なら items、失敗なら code）にそろえる。
// 失敗の詳細（detail・本文・例外の内容）は返さない。画面に出せるのは code だけ（lib/api/client.ts）。
// 通報の補足・Dropの中身・署名付き URL は個人情報や秘密情報なので、console に出さない。

import { ApiClientError } from "@/lib/api/client";
import { listReports } from "@/lib/api/generated/admin/admin";
import type {
  AdminReportItem,
  ListReportsStatus,
} from "@/lib/api/generated/models";

export type { AdminReportItem };

export type ReportsResult =
  | { ok: true; items: AdminReportItem[] }
  // code は docs/api/README.md §5 のエラーコード（通信の失敗は network_error）。分からなければ undefined。
  | { ok: false; code: string | undefined };

// GET /v1/admin/reports。status を省略すると、すべての状態を返す。例外も失敗として返し、投げない。
// 中断したときも失敗として返るので、呼び出し側は signal を見て結果を捨てる。
export async function fetchReports(
  status: ListReportsStatus | undefined,
  signal: AbortSignal,
): Promise<ReportsResult> {
  try {
    const res = await listReports(status === undefined ? {} : { status }, {
      signal,
    });
    if (res.status === 200) return { ok: true, items: res.data.items };
    return { ok: false, code: res.data.code };
  } catch (e) {
    return {
      ok: false,
      code: e instanceof ApiClientError ? e.code : undefined,
    };
  }
}
