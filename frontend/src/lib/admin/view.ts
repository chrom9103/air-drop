// 管理画面（F1、FE-20）の表示の決まり（デザインキャンバス「F1 案A」FA・FAm1〜3・FS）。
// React やブラウザに依存しないので、node のテストで確かめる。

import type {
  AdminDrop,
  AdminReportItem,
  ListReportsStatus,
} from "@/lib/api/generated/models";
import { REPORT_REASONS } from "@/lib/guidelines";

// 状態のタブ。all は status を省略して、すべての状態を読む。
export type ReportTab = ListReportsStatus | "all";

export const REPORT_TABS: readonly { tab: ReportTab; label: string }[] = [
  { tab: "open", label: "未対応" },
  { tab: "dismissed", label: "問題なし" },
  { tab: "actioned", label: "非表示" },
  { tab: "all", label: "すべて" },
];

export const DEFAULT_TAB: ReportTab = "open";

// URL の ?status= からタブを決める。知らない値・省略は未対応にする。
export function parseTab(value: string | null): ReportTab {
  return REPORT_TABS.find((t) => t.tab === value)?.tab ?? DEFAULT_TAB;
}

// タブを API の status にする（すべては省略）。
export function tabStatus(tab: ReportTab): ListReportsStatus | undefined {
  return tab === "all" ? undefined : tab;
}

// URL の ?report= から通報の ID を読む。正の整数でなければ null。
export function parseReportId(value: string | null): number | null {
  if (value === null || !/^[1-9][0-9]{0,15}$/.test(value)) return null;
  const id = Number(value);
  return Number.isSafeInteger(id) ? id : null;
}

// 空のときの文言（FS「未対応が 0 件」。ほかのタブも同じ形にする）。
export function emptyMessage(tab: ReportTab): string {
  switch (tab) {
    case "open":
      return "未対応の通報はありません";
    case "dismissed":
      return "問題なしにした通報はありません";
    case "actioned":
      return "非表示にした通報はありません";
    case "all":
      return "通報はありません";
  }
}

// 理由の文言。ガイドライン・通報の画面と同じもの（lib/guidelines）を使う。
export function reasonLabel(reason: AdminReportItem["reason"]): string {
  return REPORT_REASONS.find((r) => r.code === reason)?.label ?? "その他";
}

export function detailLabel(detail: string | null): string {
  return detail === null || detail.trim() === "" ? "（補足なし）" : detail;
}

export type DropBadge = { label: string; tone: "neutral" | "warning" };

// Drop の状態の札。非表示で未対応の通報が残っていれば、通報で自動で非表示になったもの
// （運営が「非表示にする」と、同じDropの未対応の通報はまとめて閉じるため）。
export function dropBadge(drop: AdminDrop): DropBadge {
  if (drop.status === "active") return { label: "表示中", tone: "neutral" };
  if (drop.report_count > 0) {
    return { label: "非表示（自動）", tone: "warning" };
  }
  return { label: "非表示", tone: "neutral" };
}

// 一覧の行に出す、Dropの中身の短い説明。写真・音声は頭に印を付ける（FA「（写真）中庭の…」）。
export function dropSummary(drop: AdminDrop): string {
  const marks = [
    drop.image_url !== null ? "（写真）" : "",
    drop.audio_url !== null ? "（音声）" : "",
  ].join("");
  const body = drop.body_text?.replace(/\s+/g, " ").trim() ?? "";
  return `${marks}${body}` || "（中身なし）";
}

// 同じDropへの通報（いまの一覧にあるもの）を、一覧の並び（新しい順）のまま返す。
export function reportsOfSameDrop(
  items: readonly AdminReportItem[],
  dropId: string,
): AdminReportItem[] {
  return items.filter((item) => item.drop.id === dropId);
}

// 未対応の通報の数（未対応のタブで読んだ一覧の件数）。
export function openCount(
  tab: ReportTab,
  items: readonly AdminReportItem[] | null,
): number | null {
  return tab === "open" && items !== null ? items.length : null;
}

// 通報日時（「11/29 21:40」）。timeZone は省略すると端末の時刻帯（テストで指定する）。
export function formatReportedAt(iso: string, timeZone?: string): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return "";
  const parts = new Intl.DateTimeFormat("ja-JP", {
    month: "numeric",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: "h23",
    timeZone,
  }).formatToParts(date);
  const get = (type: Intl.DateTimeFormatPartTypes) =>
    parts.find((p) => p.type === type)?.value ?? "";
  return `${get("month")}/${get("day")} ${get("hour")}:${get("minute")}`;
}

// 読み込んだ時刻（「22:18 に読み込み」）。
export function formatLoadedAt(time: number, timeZone?: string): string {
  const parts = new Intl.DateTimeFormat("ja-JP", {
    hour: "2-digit",
    minute: "2-digit",
    hourCycle: "h23",
    timeZone,
  }).formatToParts(new Date(time));
  const get = (type: Intl.DateTimeFormatPartTypes) =>
    parts.find((p) => p.type === type)?.value ?? "";
  return `${get("hour")}:${get("minute")} に読み込み`;
}
