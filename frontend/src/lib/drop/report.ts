// 通報（FE-19、docs/pages/map.md B4）の入力の判定と、通報する通信（POST /v1/drops/{id}/reports）。
// 見た目は src/components/drop/report-sheet.tsx。React やブラウザに依存しないので、node のテストで確かめる。
// 補足は利用者の書いた文なので、console に出さない（docs/logging-and-errors.md）。
// 失敗の詳細（detail・本文・例外の内容）は返さない。画面に出せるのは code だけ（lib/api/client.ts）。

import { ApiClientError } from "@/lib/api/client";
import { getErrorMessage } from "@/lib/api/error-messages";
import { reportDrop } from "@/lib/api/generated/drops/drops";
import type { ReportReasonCode } from "@/lib/guidelines";
import { isDropId } from "@/lib/overlay/query";
import { countChars } from "@/lib/post/validate";

// 補足の上限（docs/api/v1/drops.md。サーバーと同じく文字（コードポイント）で数える）。
export const REPORT_DETAIL_MAX_LENGTH = 500;

// 文言（デザインキャンバス「通報の状態とエラー」。成功と 409 はユーザーが案どおりに決めた）。
// 通報の知らせを出しておく時間（ミリ秒。仮の値。デザインキャンバス「通報の状態とエラー」の 4 秒）。
export const REPORTED_NOTICE_MS = 4000;

export const REPORTED_MESSAGE = "通報しました。運営が確かめます";
export const ALREADY_REPORTED_MESSAGE = getErrorMessage("already_reported");
export const REPORT_FAILED_MESSAGE =
  "通報できませんでした。少し待ってから試してください";
export const REASON_REQUIRED_MESSAGE = "理由を1つ選んでください";

export type ReportForm = {
  reason: ReportReasonCode | null;
  detail: string;
};

export type ReportFormCheck =
  | { kind: "ready" }
  // ボタンの下に出す理由（押せない）。
  | { kind: "no_reason" }
  // 補足が長すぎる。over は超えた字数。欄を赤くする。
  | { kind: "too_long"; over: number };

// 送れるか。補足が長すぎるときは、理由を選んでいても押せない。
export function checkReportForm(form: ReportForm): ReportFormCheck {
  const length = countChars(form.detail);
  if (length > REPORT_DETAIL_MAX_LENGTH) {
    return { kind: "too_long", over: length - REPORT_DETAIL_MAX_LENGTH };
  }
  if (form.reason === null) return { kind: "no_reason" };
  return { kind: "ready" };
}

export function detailError(check: ReportFormCheck): string | null {
  if (check.kind !== "too_long") return null;
  return `${check.over}字多いです。${REPORT_DETAIL_MAX_LENGTH}字以内にしてください`;
}

export type ReportOutcome =
  | { ok: true }
  // code は docs/api/README.md §5 のエラーコード（通信の失敗は network_error）。分からなければ undefined。
  | { ok: false; code: string | undefined };

// POST /v1/drops/{id}/reports。例外も失敗として返し、投げない。
// 補足が空・空白だけなら送らない（サーバーも補足なしとして受け付ける）。
// 中断したときも失敗として返るので、呼び出し側は signal を見て結果を捨てる。
export async function reportDropAt(
  id: string,
  reason: ReportReasonCode,
  detail: string,
  signal: AbortSignal,
): Promise<ReportOutcome> {
  // ID はパスに入るので、uuid の形でなければ送らない。
  if (!isDropId(id)) return { ok: false, code: "not_found" };
  try {
    const res = await reportDrop(
      id,
      detail.trim() === "" ? { reason } : { reason, detail },
      { signal },
    );
    if (res.status === 204) return { ok: true };
    return { ok: false, code: (res.data as { code?: string }).code };
  } catch (e) {
    return {
      ok: false,
      code: e instanceof ApiClientError ? e.code : undefined,
    };
  }
}

export type ReportResult =
  // 通報できた（409 already_reported も、もう通報してあるので同じに扱う）。シートを閉じて、旗を塗りにし、message を出す。
  | { kind: "reported"; message: string }
  // ログイン（A2）へ戻す。
  | { kind: "login" }
  // 同意とニックネームの画面（A4）を出す。
  | { kind: "onboarding" }
  // 存在しない・寿命が尽きた・非表示・拾っていない（区別しない）。シートを閉じ、B4 を「このDropは空気に溶けました」にする。
  | { kind: "gone" }
  // 投稿停止中など。シートの中に文言を出し、ボタンを押せなくする。
  | { kind: "blocked"; message: string }
  // 通信の失敗・429・500 など。シートの中に文言を出し、入力を残して、もう一度押せる。
  | { kind: "retry"; message: string };

// 通信の結果から行き先を決める（docs/api/README.md §5、デザインキャンバス「通報の状態とエラー」）。
export function reportResult(outcome: ReportOutcome): ReportResult {
  if (outcome.ok) return { kind: "reported", message: REPORTED_MESSAGE };
  switch (outcome.code) {
    case "already_reported":
      return { kind: "reported", message: ALREADY_REPORTED_MESSAGE };
    case "unauthorized":
      return { kind: "login" };
    case "guidelines_required":
    case "nickname_required":
      return { kind: "onboarding" };
    case "not_found":
      return { kind: "gone" };
    case "suspended":
    case "forbidden":
      return { kind: "blocked", message: getErrorMessage(outcome.code) };
    default:
      return { kind: "retry", message: REPORT_FAILED_MESSAGE };
  }
}
