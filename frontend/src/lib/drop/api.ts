// Drop を拾う・読む（POST /v1/drops/{id}/catch、GET /v1/drops/{id}。docs/api/v1/drops.md）通信と、失敗したときの行き先（FE-09）。
// 中身・位置・署名付き URL は個人情報なので、console に出さない（docs/logging-and-errors.md）。
// 失敗の詳細（detail・本文・例外の内容）は返さない。画面に出せるのは code だけ（lib/api/client.ts）。

import { ApiClientError } from "@/lib/api/client";
import { getErrorMessage } from "@/lib/api/error-messages";
import { catchDrop, getDrop } from "@/lib/api/generated/drops/drops";
import type { DropView } from "@/lib/api/generated/models";
import type { GeoPosition } from "@/lib/geolocation/state";

export type { DropView };

export type DropOutcome =
  | { ok: true; drop: DropView }
  // code は docs/api/README.md §5 のエラーコード（通信の失敗は network_error）。分からなければ undefined。
  | { ok: false; code: string | undefined };

type DropResponse = { status: number; data: unknown };

async function toOutcome(
  request: () => Promise<DropResponse>,
): Promise<DropOutcome> {
  try {
    const res = await request();
    if (res.status === 200) return { ok: true, drop: res.data as DropView };
    return { ok: false, code: (res.data as { code?: string }).code };
  } catch (e) {
    return {
      ok: false,
      code: e instanceof ApiClientError ? e.code : undefined,
    };
  }
}

// POST /v1/drops/{id}/catch。25m（＋誤差）以内なら中身を返す。もう一度拾っても結果は同じ。
// 例外も失敗として返し、投げない。中断したときも失敗として返るので、呼び出し側は signal を見て結果を捨てる。
export function catchDropAt(
  id: string,
  position: Pick<GeoPosition, "lat" | "lng" | "accuracyM">,
  signal: AbortSignal,
): Promise<DropOutcome> {
  return toOutcome(() =>
    catchDrop(
      id,
      {
        position: {
          lat: position.lat,
          lng: position.lng,
          accuracy_m: position.accuracyM,
        },
      },
      { signal },
    ),
  );
}

// GET /v1/drops/{id}。拾った Drop と自分の Drop なら中身を返し、それ以外は 404。
export function fetchDrop(
  id: string,
  signal: AbortSignal,
): Promise<DropOutcome> {
  return toOutcome(() => getDrop(id, { signal }));
}

export type DropFailure =
  // ログイン（A2）へ戻す。
  | { kind: "login" }
  // A4（同意とニックネーム）を出す。
  | { kind: "onboarding" }
  // 存在しない・寿命が尽きた・非表示・拾っていない（区別しない）。「このDropは空気に溶けました」。
  | { kind: "gone" }
  // サーバー（正確な位置）では 25m（＋誤差）より遠かった。B2 に切り替える。
  | { kind: "far" }
  // 位置の確認で断られた。文言と「もう一度拾う」を出す。
  | { kind: "blocked"; message: string }
  // そのほか（429・500・通信の失敗など）。文言と「もう一度試す」を出す。
  | { kind: "retry"; message: string };

// 失敗の code から行き先を決める（docs/api/README.md §5）。
export function dropFailure(code: string | undefined): DropFailure {
  switch (code) {
    case "unauthorized":
      return { kind: "login" };
    case "guidelines_required":
    case "nickname_required":
      return { kind: "onboarding" };
    case "not_found":
      return { kind: "gone" };
    case "out_of_range":
      return { kind: "far" };
    case "low_accuracy":
    case "position_rejected":
    case "out_of_campus":
      return { kind: "blocked", message: getErrorMessage(code) };
    default:
      return { kind: "retry", message: getErrorMessage(code) };
  }
}
