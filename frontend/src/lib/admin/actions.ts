// 管理画面（F1、FE-20）の操作：非表示にする・問題なし・このDropを削除（docs/api/v1/admin.md）。
// 通信と、結果に応じた一覧の書き換え・文言の決め方を持つ（デザインキャンバス「F1 の状態とエラー」FS）。
// React やブラウザに依存しないので、node のテストで確かめる。
// 失敗の詳細（detail・本文・例外の内容）は返さない。画面に出せるのは code だけ（lib/api/client.ts）。

import { ApiClientError } from "@/lib/api/client";
import {
  deleteDropAsAdmin,
  resolveReport,
} from "@/lib/api/generated/admin/admin";
import type { AdminDrop, AdminReportItem } from "@/lib/api/generated/models";
import { isDropId } from "@/lib/overlay/query";

export type AdminAction = "hide" | "dismiss" | "delete";

export type ActionOutcome =
  | { ok: true }
  // code は docs/api/README.md §5 のエラーコード（通信の失敗は network_error）。分からなければ undefined。
  | { ok: false; code: string | undefined };

function codeOf(e: unknown): string | undefined {
  return e instanceof ApiClientError ? e.code : undefined;
}

// 操作を送る。hide・dismiss は POST /v1/admin/reports/{id}/resolve、delete は DELETE /v1/admin/drops/{id}。
// 例外も失敗として返し、投げない。
export async function runAdminAction(
  action: AdminAction,
  item: AdminReportItem,
): Promise<ActionOutcome> {
  try {
    if (action === "delete") {
      // ID はパスに入るので、uuid の形でなければ送らない。
      if (!isDropId(item.drop.id)) return { ok: false, code: "not_found" };
      const res = await deleteDropAsAdmin(item.drop.id);
      if (res.status === 204) return { ok: true };
      return { ok: false, code: res.data.code };
    }
    const res = await resolveReport(item.id, { action });
    if (res.status === 204) return { ok: true };
    return { ok: false, code: res.data.code };
  } catch (e) {
    return { ok: false, code: codeOf(e) };
  }
}

// 通報で自動で非表示になっているか（view.ts の dropBadge と同じ見分け方）。
export function isAutoHidden(drop: AdminDrop): boolean {
  return drop.status === "hidden" && drop.report_count > 0;
}

// ボタンの文言。自動で非表示のときは「非表示のままにする」「問題なし・戻す」と書く（FS）。
export function actionLabel(action: AdminAction, drop: AdminDrop): string {
  switch (action) {
    case "hide":
      return isAutoHidden(drop) ? "非表示のままにする" : "非表示にする";
    case "dismiss":
      return isAutoHidden(drop) ? "問題なし・戻す" : "問題なし";
    case "delete":
      return "このDropを削除";
  }
}

// 押したボタンの、送っている間の文言（FS「操作している途中」）。
export function busyLabel(action: AdminAction): string {
  switch (action) {
    case "hide":
      return "非表示にしています…";
    case "dismiss":
      return "問題なしにしています…";
    case "delete":
      return "削除しています…";
  }
}

// できたときの知らせ（FS「できた（204）」）。
export function doneMessage(action: AdminAction): string {
  switch (action) {
    case "hide":
      return "非表示にしました";
    case "dismiss":
      return "問題なしにしました";
    case "delete":
      return "削除しました";
  }
}

// 自動で非表示のときの帯の文言（FAm3）。
export function autoHiddenMessage(drop: AdminDrop): string {
  return `通報が ${drop.report_count} 件になり、自動で隠れています。「問題なし・戻す」で地図に戻ります`;
}

// 一覧から外す範囲。drop：同じDropの行をまとめて、report：その通報の 1 行だけ。
export type RemoveScope = "drop" | "report";

// できたときに外す範囲。表示中のDropの「問題なし」は、選んでいる通報 1 件だけを閉じる。
// 非表示・削除・自動で非表示のときの「問題なし・戻す」は、同じDropの未対応の通報がまとめて閉じる。
export function successScope(
  action: AdminAction,
  item: AdminReportItem,
): RemoveScope {
  if (action === "dismiss" && item.drop.status === "active") return "report";
  return "drop";
}

// 一覧から行を外す。report なら、同じDropのほかの行の未対応の数を 1 つ減らす。
export function removeFromList(
  items: readonly AdminReportItem[],
  item: AdminReportItem,
  scope: RemoveScope,
): AdminReportItem[] {
  if (scope === "drop") {
    return items.filter((i) => i.drop.id !== item.drop.id);
  }
  return items
    .filter((i) => i.id !== item.id)
    .map((i) =>
      i.drop.id === item.drop.id
        ? {
            ...i,
            drop: {
              ...i.drop,
              report_count: Math.max(0, i.drop.report_count - 1),
            },
          }
        : i,
    );
}

export const ACTION_FAILED_MESSAGE =
  "できませんでした。少し待ってから試してください";
export const ALREADY_RESOLVED_MESSAGE = "すでに対応されていました";
export const DROP_GONE_MESSAGE = "このDropはもうありません";

export type ActionFailure =
  // 運営でなくなった・ログインが切れた。アプリの地図へ戻す。
  | { kind: "leave" }
  // 行を外して知らせる。reload なら、ほかの運営メンバーの対応を映すために一覧を読み直す。
  | { kind: "removed"; scope: RemoveScope; message: string; reload: boolean }
  // そのほか（400・429・500・通信の失敗など）。詳細の中に文言を出す。
  | { kind: "retry"; message: string };

export function actionFailure(code: string | undefined): ActionFailure {
  switch (code) {
    case "unauthorized":
    case "forbidden":
      return { kind: "leave" };
    // ほかの運営メンバーが先に対応した（FS「409 already_resolved」）。
    case "already_resolved":
      return {
        kind: "removed",
        scope: "report",
        message: ALREADY_RESOLVED_MESSAGE,
        reload: true,
      };
    // 寿命が尽きて消えた・ほかの人が削除した（通報の記録も連鎖で消える）。FS「404 not_found」。
    case "not_found":
      return {
        kind: "removed",
        scope: "drop",
        message: DROP_GONE_MESSAGE,
        reload: false,
      };
    default:
      return { kind: "retry", message: ACTION_FAILED_MESSAGE };
  }
}

// 削除の確かめに出す、Dropの短い説明（FS「ひかり・中庭の噴水の前で…」）。
export function deleteTargetLabel(drop: AdminDrop): string {
  const body = drop.body_text?.replace(/\s+/g, " ").trim() ?? "";
  const media = [
    drop.image_url !== null ? "写真" : null,
    drop.audio_url !== null ? "音声" : null,
  ]
    .filter(Boolean)
    .join("・");
  return [drop.display_name, body || (media ? `（${media}）` : "")]
    .filter(Boolean)
    .join("・");
}
