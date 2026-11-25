// Drop を置く（POST /v1/drops、docs/api/v1/drops.md）通信と、失敗したときの行き先（FE-11）。
// Drop の中身と位置は個人情報なので、console に出さない（docs/logging-and-errors.md）。
// 失敗の詳細（detail・本文・例外の内容）は返さない。画面に出せるのは code だけ（lib/api/client.ts）。

import { ApiClientError } from "@/lib/api/client";
import { getErrorMessage } from "@/lib/api/error-messages";
import { placeDrop } from "@/lib/api/generated/drops/drops";
import type { PlaceRequest, PlaceResult } from "@/lib/api/generated/models";
import type { GeoPosition } from "@/lib/geolocation/state";
import type { Draft } from "./draft";
import { checkBody, checkHandleName } from "./validate";

export type { PlaceResult };

// 下書きと現在地から、送る本文を作る。送れない下書き（本文がない・誤りがある）なら null。
// 本文は入力のまま、ハンドルネームは前後の空白を除いて送る。空欄は null（ニックネームで投稿される）。
// 写真・音声は FE-12・FE-13 で足す。
export function buildPlaceRequest(
  draft: Draft,
  position: Pick<GeoPosition, "lat" | "lng" | "accuracyM">,
): PlaceRequest | null {
  const body = checkBody(draft.bodyText);
  const handle = checkHandleName(draft.handleName);
  if (body.kind !== "ok") return null;
  if (handle.kind !== "ok" && handle.kind !== "empty") return null;
  return {
    position: {
      lat: position.lat,
      lng: position.lng,
      accuracy_m: position.accuracyM,
    },
    handle_name: handle.kind === "ok" ? handle.value : null,
    body_text: body.value,
    image_path: null,
    audio_path: null,
    audio_duration_ms: null,
  };
}

export type PlaceOutcome =
  | { ok: true; result: PlaceResult }
  // code は docs/api/README.md §5 のエラーコード（通信の失敗は network_error）。分からなければ undefined。
  | { ok: false; code: string | undefined };

// POST /v1/drops。例外も失敗として返し、投げない。
// 呼び出し側が中断しないので（置けたかどうか分からなくなるため）、AbortSignal は渡さない。
export async function sendPlace(request: PlaceRequest): Promise<PlaceOutcome> {
  try {
    const res = await placeDrop(request);
    if (res.status === 201) return { ok: true, result: res.data };
    return { ok: false, code: res.data.code };
  } catch (e) {
    return {
      ok: false,
      code: e instanceof ApiClientError ? e.code : undefined,
    };
  }
}

export type PlaceFailure =
  // ログイン（A2）へ戻す。
  | { kind: "login" }
  // A4（同意とニックネーム）を出す。終わったら P2 に戻る。
  | { kind: "onboarding" }
  // 入力の段階に戻し、「プレビューを見る」の上に文言を出す（どの欄のせいかは分からない）。
  | { kind: "input"; message: string }
  // P2 のまま失敗の帯を出し、もう一度長押しで送れるようにする。
  | { kind: "retry"; message: string };

// 失敗の code から行き先を決める（docs/pages/post.md、デザインキャンバス「C1 バリデーション一覧」）。
export function placeFailure(code: string | undefined): PlaceFailure {
  switch (code) {
    case "unauthorized":
      return { kind: "login" };
    case "nickname_required":
    case "guidelines_required":
      return { kind: "onboarding" };
    case "invalid_request":
      return { kind: "input", message: getErrorMessage(code) };
    default:
      return { kind: "retry", message: getErrorMessage(code) };
  }
}
