// O2 ボタン（FE-10、docs/pages/README.md 3.1）の、押せるかの判定と、O2 を送る通信（POST /v1/drops/{id}/o2）。
// Drop の中身のシート・自分の Drop・拾った Drop の一覧で共通に使う。部品は src/components/drop/o2-button.tsx。
// React やブラウザに依存しないので、node のテストで確かめる。
// 位置は個人情報なので、console に出さない（docs/logging-and-errors.md）。
// 失敗の詳細（detail・本文・例外の内容）は返さない。画面に出せるのは code だけ（lib/api/client.ts）。

import { ApiClientError } from "@/lib/api/client";
import { getErrorMessage } from "@/lib/api/error-messages";
import { sendO2 } from "@/lib/api/generated/drops/drops";
import type { O2Result } from "@/lib/api/generated/models";
import type { GeoPosition } from "@/lib/geolocation/state";
import {
  type ActionBlock,
  actionBlockMessage,
} from "@/lib/location/action-block";
import { type O2Tank, tankLevel } from "@/lib/me/tank";
import { isDropId } from "@/lib/overlay/query";

export type { O2Result };

export type O2ButtonInput = {
  // 位置の問題（lib/location/action-block.ts）。なければ null。
  block: ActionBlock | null;
  // Drop から 25m（＋誤差）以内か。分からなければ null（押せない）。
  near: boolean | null;
  // タンクの状態。読めていなければ null（押せるようにして、判定はサーバーに任せる）。
  tank: O2Tank | null;
  nowMs: number;
};

export type O2ButtonState =
  | { kind: "ready" }
  // reason はボタンの下に出す文言（案）。
  | { kind: "disabled"; reason: string };

// 文言（案）。docs/pages/README.md 3.1 の表。
export const FAR_MESSAGE = "近くに行くと送れます";
export const LOW_ACCURACY_MESSAGE =
  "位置がはっきりしません。窓際か屋外で試してください";

// 押せるか。位置の問題 → 遠い → タンクの順に見る。
// 位置に問題があると距離も確かでないので先に見る。タンクは近づけば済む理由のあとに出す。
export function o2ButtonState({
  block,
  near,
  tank,
  nowMs,
}: O2ButtonInput): O2ButtonState {
  if (block) {
    return {
      kind: "disabled",
      reason:
        block.kind === "low_accuracy"
          ? LOW_ACCURACY_MESSAGE
          : actionBlockMessage(block, "o2").hint,
    };
  }
  if (near !== true) return { kind: "disabled", reason: FAR_MESSAGE };
  if (tank !== null && tankLevel(tank, nowMs) < 1) {
    return {
      kind: "disabled",
      reason: `タンクが満タンになると送れます（あと${tankMinutesLeft(tank, nowMs)}分）`,
    };
  }
  return { kind: "ready" };
}

// 満タンまでの残り（分、切り上げ。最小 1）。満タンなら 0。
export function tankMinutesLeft(tank: O2Tank, nowMs: number): number {
  if (tank.ready || tank.ready_at === null) return 0;
  const readyAt = Date.parse(tank.ready_at);
  if (Number.isNaN(readyAt) || readyAt <= nowMs) return 0;
  return Math.max(1, Math.ceil((readyAt - nowMs) / 60_000));
}

export type O2Outcome =
  | { ok: true; result: O2Result }
  // code は docs/api/README.md §5 のエラーコード（通信の失敗は network_error）。分からなければ undefined。
  | { ok: false; code: string | undefined };

// POST /v1/drops/{id}/o2。例外も失敗として返し、投げない。
// 中断したときも失敗として返るので、呼び出し側は signal を見て結果を捨てる。
export async function sendO2At(
  id: string,
  position: Pick<GeoPosition, "lat" | "lng" | "accuracyM">,
  signal: AbortSignal,
): Promise<O2Outcome> {
  // ID はパスに入るので、uuid の形でなければ送らない。
  if (!isDropId(id)) return { ok: false, code: "not_found" };
  try {
    const res = await sendO2(
      id,
      {
        position: {
          lat: position.lat,
          lng: position.lng,
          accuracy_m: position.accuracyM,
        },
      },
      { signal },
    );
    if (res.status === 200) return { ok: true, result: res.data };
    return { ok: false, code: (res.data as { code?: string }).code };
  } catch (e) {
    return {
      ok: false,
      code: e instanceof ApiClientError ? e.code : undefined,
    };
  }
}

export type O2Failure =
  // ログイン（A2）へ戻す。
  | { kind: "login" }
  // 同意とニックネームの画面（A4）を出す。
  | { kind: "onboarding" }
  // 存在しない・寿命が尽きた・非表示・拾っていない（区別しない）。「このDropは空気に溶けました」。
  | { kind: "gone" }
  // 文言を出す。refreshTank なら、タンクの状態を読み直す（409 tank_not_full。端末の時計のずれなど）。
  | { kind: "message"; message: string; refreshTank: boolean };

// 失敗の code から行き先を決める（docs/api/README.md §5）。
export function o2Failure(code: string | undefined): O2Failure {
  switch (code) {
    case "unauthorized":
      return { kind: "login" };
    case "guidelines_required":
    case "nickname_required":
      return { kind: "onboarding" };
    case "not_found":
      return { kind: "gone" };
    case "tank_not_full":
      return {
        kind: "message",
        message: getErrorMessage(code),
        refreshTank: true,
      };
    // ぼかした位置では範囲内に見えても、正確な位置では遠かった。
    case "out_of_range":
      return { kind: "message", message: FAR_MESSAGE, refreshTank: false };
    default:
      return {
        kind: "message",
        message: getErrorMessage(code),
        refreshTank: false,
      };
  }
}
