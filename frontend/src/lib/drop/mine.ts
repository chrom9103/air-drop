// 自分の Drop（D1、FE-15、docs/pages/lists.md）の通信と、一覧に出すものの決め方。
// 一覧は GET /v1/me/drops、削除は DELETE /v1/drops/{id}（docs/api/v1/me.md、drops.md）。
// React やブラウザに依存しないので、node のテストで確かめる。
// 中身の見出し・位置は個人情報なので、console に出さない（docs/logging-and-errors.md）。
// 失敗の詳細（detail・本文・例外の内容）は返さない。画面に出せるのは code だけ（lib/api/client.ts）。

import { ApiClientError } from "@/lib/api/client";
import { getErrorMessage } from "@/lib/api/error-messages";
import { deleteDrop } from "@/lib/api/generated/drops/drops";
import { listMyDrops } from "@/lib/api/generated/me/me";
import type { DropListItem, DropPreview } from "@/lib/api/generated/models";
import type { GeoPosition } from "@/lib/geolocation/state";
import { distanceM, type LatLng } from "@/lib/map/geo";
import { isDropId } from "@/lib/overlay/query";

export type { DropListItem };

export type ListOutcome =
  | { ok: true; items: DropListItem[] }
  // code は docs/api/README.md §5 のエラーコード（通信の失敗は network_error）。分からなければ undefined。
  | { ok: false; code: string | undefined };

function codeOf(e: unknown): string | undefined {
  return e instanceof ApiClientError ? e.code : undefined;
}

// GET /v1/me/drops。位置を渡すと、25m（＋誤差）以内か（in_range）が付く。渡さなければ null。
// この位置は判定にだけ使われ、サーバーで記録されない（docs/api/v1/me.md）。
// 例外も失敗として返し、投げない。中断したときも失敗として返るので、呼び出し側は signal を見て結果を捨てる。
export async function fetchMyDrops(
  position: Pick<GeoPosition, "lat" | "lng" | "accuracyM"> | null,
  signal: AbortSignal,
): Promise<ListOutcome> {
  try {
    const res = await listMyDrops(
      position
        ? {
            lat: position.lat,
            lng: position.lng,
            accuracy_m: position.accuracyM,
          }
        : undefined,
      { signal },
    );
    if (res.status === 200) return { ok: true, items: res.data.items };
    return { ok: false, code: res.data.code };
  } catch (e) {
    return { ok: false, code: codeOf(e) };
  }
}

export type DeleteOutcome =
  { ok: true } | { ok: false; code: string | undefined };

// DELETE /v1/drops/{id}。成功は 204（仮。API-06-0）。例外も失敗として返し、投げない。
export async function deleteMyDrop(id: string): Promise<DeleteOutcome> {
  // ID はパスに入るので、uuid の形でなければ送らない。
  if (!isDropId(id)) return { ok: false, code: "not_found" };
  try {
    const res = await deleteDrop(id);
    if (res.status === 204) return { ok: true };
    return { ok: false, code: res.data.code };
  } catch (e) {
    return { ok: false, code: codeOf(e) };
  }
}

export type ListFailure =
  // ログイン（A2）へ戻す。
  | { kind: "login" }
  // 同意とニックネームの画面（A4）を出す。
  | { kind: "onboarding" }
  // そのほか（429・500・通信の失敗など）。エラーの帯と「もう一度読み込む」を出す。
  | { kind: "retry" };

// 一覧を読めなかったときの行き先（docs/api/README.md §5）。
export function listFailure(code: string | undefined): ListFailure {
  switch (code) {
    case "unauthorized":
      return { kind: "login" };
    case "guidelines_required":
    case "nickname_required":
      return { kind: "onboarding" };
    default:
      return { kind: "retry" };
  }
}

// 削除できなかったときに行の下に出す文言（デザインキャンバス「行の状態（正常系以外）」の案）。
export const DELETE_FAILED_MESSAGE =
  "削除できませんでした。少し待ってから試してください";

export type DeleteFailure =
  | { kind: "login" }
  | { kind: "onboarding" }
  // もう寿命が尽きていた・すでにない（403 forbidden・404）。行を消し、「このDropは空気に溶けました」を出す。
  | { kind: "gone"; message: string }
  // そのほか（429・500・通信の失敗など）。行の下に文言を出す。
  | { kind: "retry"; message: string };

export function deleteFailure(code: string | undefined): DeleteFailure {
  switch (code) {
    case "unauthorized":
      return { kind: "login" };
    case "guidelines_required":
    case "nickname_required":
      return { kind: "onboarding" };
    // 一覧に出すのは自分の Drop だけなので、403 forbidden は寿命が尽きていたか非表示になったとき（docs/api/v1/drops.md）。
    case "forbidden":
    case "not_found":
      return { kind: "gone", message: getErrorMessage("not_found") };
    default:
      return { kind: "retry", message: DELETE_FAILED_MESSAGE };
  }
}

// 行の見出し。本文がなければ、何が入っているかを補助の文字色で出す（デザインキャンバス「D1・D2 の共通の部品」）。
export function previewLabel(preview: DropPreview): {
  text: string;
  // 本文ではなく、補った文言か。
  placeholder: boolean;
} {
  const text = preview.text?.trim();
  if (text) return { text, placeholder: false };
  if (preview.has_image && preview.has_audio) {
    return { text: "写真と音声のDrop", placeholder: true };
  }
  if (preview.has_image) return { text: "写真のDrop", placeholder: true };
  if (preview.has_audio) return { text: "音声のDrop", placeholder: true };
  return { text: "Drop", placeholder: true };
}

const MINUTE_MS = 60 * 1000;
const HOUR_MS = 60 * MINUTE_MS;
const DAY_MS = 24 * HOUR_MS;

// 一覧の行の残り寿命（案。デザインキャンバス「D1・D2 の共通の部品」）。期限を過ぎていれば null。
// B4 の見出し（lib/drop/remaining.ts）より短くし、段階の境目（3 日）で単位を変える。
// - 3 日以上：「残り 5日」
// - 1 日以上：「残り 1日 4時間」（時間が 0 なら「残り 1日」）
// - 1 時間以上：「残り 9時間」
// - 1 分以上：「残り 40分」
// - 1 分未満：「まもなく溶けます」
// 端数は切り捨てる（残りを長く見せないため）。
export function listRemainingLabel(
  expiresAt: number,
  now: number,
): string | null {
  const remaining = expiresAt - now;
  if (remaining <= 0) return null;
  if (remaining < MINUTE_MS) return "まもなく溶けます";
  const days = Math.floor(remaining / DAY_MS);
  if (days >= 3) return `残り ${days}日`;
  const hours = Math.floor((remaining % DAY_MS) / HOUR_MS);
  if (days > 0) {
    return hours > 0 ? `残り ${days}日 ${hours}時間` : `残り ${days}日`;
  }
  if (hours > 0) return `残り ${hours}時間`;
  return `残り ${Math.floor(remaining / MINUTE_MS)}分`;
}

// 残り寿命を警告の文字色で出すか（3 時間未満。光の粒のいちばん小さい段階と同じ境目。案）。
export function isExpiringSoon(expiresAt: number, now: number): boolean {
  return expiresAt - now < 3 * HOUR_MS;
}

// 画面に出す行。寿命が尽きたものを除き、残り寿命が短い順に並べる（API と同じ順。O2 で延びたものも並べ直す）。
// 同じ期限なら ID の順にして、並びが揺れないようにする。
export function visibleItems(
  items: readonly DropListItem[],
  now: number,
): DropListItem[] {
  return items
    .filter((item) => Date.parse(item.expires_at) > now)
    .sort(
      (a, b) =>
        Date.parse(a.expires_at) - Date.parse(b.expires_at) ||
        a.id.localeCompare(b.id),
    );
}

// O2 を送れて寿命が延びた行を書き換える（もとの一覧は変えない）。
export function extendItem(
  items: readonly DropListItem[],
  id: string,
  expiresAt: string,
): DropListItem[] {
  return items.map((item) =>
    item.id === id ? { ...item, expires_at: expiresAt } : item,
  );
}

// 25m 以内か（in_range）を判定し直すために、一覧を読み直すか。
// 前に位置なしで読んでいて位置が分かった、または前に読んだ位置から thresholdM 以上動いたら読み直す。
// 位置がなくなったときは読み直さない（前の判定を残す。O2 を送るかはボタンが位置の問題で止める）。
export function shouldReloadForPosition(
  loadedAt: LatLng | null,
  current: LatLng | null,
  thresholdM: number,
): boolean {
  if (!current) return false;
  if (!loadedAt) return true;
  return distanceM(loadedAt, current) >= thresholdM;
}

// オフラインの帯の「○分前に読み込んだ一覧です」。1 分未満は「1分以内に」、1 時間以上は「○時間前に」。
export function loadedAgoLabel(loadedAt: number, now: number): string {
  const elapsed = now - loadedAt;
  if (elapsed < MINUTE_MS) return "1分以内に読み込んだ一覧です";
  if (elapsed < HOUR_MS) {
    return `${Math.floor(elapsed / MINUTE_MS)}分前に読み込んだ一覧です`;
  }
  return `${Math.floor(elapsed / HOUR_MS)}時間前に読み込んだ一覧です`;
}
