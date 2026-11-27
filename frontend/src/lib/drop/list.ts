// 一覧（D1 自分の Drop・D2 拾った Drop、docs/pages/lists.md）で共通の、通信の形と、一覧に出すものの決め方。
// それぞれの通信は lib/drop/mine.ts（GET /v1/me/drops・DELETE /v1/drops/{id}）と lib/drop/picked.ts（GET /v1/me/catches）。
// React やブラウザに依存しないので、node のテストで確かめる。
// 中身の見出し・位置は個人情報なので、console に出さない（docs/logging-and-errors.md）。
// 失敗の詳細（detail・本文・例外の内容）は返さない。画面に出せるのは code だけ（lib/api/client.ts）。

import { ApiClientError } from "@/lib/api/client";
import type { DropListItem, DropPreview } from "@/lib/api/generated/models";
import type { GeoPosition } from "@/lib/geolocation/state";
import { distanceM, type LatLng } from "@/lib/map/geo";

export type { DropListItem };

export type ListOutcome =
  | { ok: true; items: DropListItem[] }
  // code は docs/api/README.md §5 のエラーコード（通信の失敗は network_error）。分からなければ undefined。
  | { ok: false; code: string | undefined };

// 一覧の通信が受け取る位置。25m（＋誤差）以内か（in_range）の判定に使う。
export type ListPosition = Pick<GeoPosition, "lat" | "lng" | "accuracyM">;

// 一覧を読む関数の形（lib/drop/list-store.ts が受ける）。
export type FetchList = (
  position: ListPosition | null,
  signal: AbortSignal,
) => Promise<ListOutcome>;

export function codeOf(e: unknown): string | undefined {
  return e instanceof ApiClientError ? e.code : undefined;
}

// 一覧の API のクエリ。位置を渡すと in_range が付き、渡さなければ null（docs/api/v1/me.md）。
// この位置は判定にだけ使われ、サーバーで記録されない。
export function positionQuery(position: ListPosition | null) {
  return position
    ? { lat: position.lat, lng: position.lng, accuracy_m: position.accuracyM }
    : undefined;
}

// 一覧の API の応答を ListOutcome にする。例外も失敗として返し、投げない。
// 中断したときも失敗として返るので、呼び出し側は signal を見て結果を捨てる。
export async function toListOutcome(
  request: () => Promise<{ status: number; data: unknown }>,
): Promise<ListOutcome> {
  try {
    const res = await request();
    if (res.status === 200) {
      return { ok: true, items: (res.data as { items: DropListItem[] }).items };
    }
    return { ok: false, code: (res.data as { code?: string }).code };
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
