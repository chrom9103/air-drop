// 地図（B1）の上に出す状態の表示を決める（FE-18、docs/pages/states.md、デザインキャンバス「FE-18 状態の一覧」）。
// React やブラウザに依存しないので、node のテストで確かめる。
// 位置は個人情報なので、console や localStorage に出さない（docs/logging-and-errors.md）。
//
// 出すのは 1 つだけ。上ほど優先する。
// 1. 警告の帯：拒否 → 使えないブラウザ → 現在地を取得できない → オフライン → 誤差が上限超え → キャンパスの外
// 2. エラーの帯：光の粒を読み込めない（オンラインのとき）
// 3. 白い札：現在地を探している → 現在地を更新できない（直前の位置で表示中）
// 置く・拾うの判定（actionBlock）とは、オフラインの位置だけが違う。地図では、探している途中でも
// オフラインを先に知らせる（探している途中は帯ではなく札なので、帯を優先する）。

import type { GeolocationState } from "@/lib/geolocation/state";
import type { CampusBoundary } from "@/lib/map/campus";
import { type ActionBlock, actionBlock } from "./action-block";

export type MapStatus =
  // 警告の帯。操作できない理由。
  | { kind: "warning"; block: ActionBlock }
  // エラーの帯。光の粒を読み込めなかった。
  | { kind: "markers_failed" }
  // 白い札。現在地を探している。
  | { kind: "locating" }
  // 白い札。現在地を更新できず、since（ミリ秒）に取った直前の位置を出している。操作は止めない。
  | { kind: "stale"; since: number };

export type MapStatusInput = {
  geo: GeolocationState;
  campus: CampusBoundary | null;
  online: boolean;
  maxAccuracyM: number;
  // 光の粒の全件の読み込みに、最後に失敗したか。
  markersFailed: boolean;
};

export function mapStatus({
  geo,
  campus,
  online,
  maxAccuracyM,
  markersFailed,
}: MapStatusInput): MapStatus | null {
  // オフラインは、位置の理由との順番を変えるので、ここで見る。
  const block = actionBlock({ geo, campus, online: true, maxAccuracyM });
  const searching = block?.kind === "no_position" && block.searching;

  if (block && !searching) {
    // 位置がない・拒否・使えないブラウザは、通信より先に出す。
    if (
      block.kind === "denied" ||
      block.kind === "unsupported" ||
      block.kind === "no_position"
    ) {
      return { kind: "warning", block };
    }
  }
  if (!online) return { kind: "warning", block: { kind: "offline" } };
  if (block && !searching) return { kind: "warning", block };
  if (markersFailed) return { kind: "markers_failed" };
  if (searching) return { kind: "locating" };
  const since = staleSince(geo);
  if (since !== null) return { kind: "stale", since };
  return null;
}

// 現在地を更新できず、直前の位置を出しているとき、その位置を取った時刻。そうでなければ null。
// 地図の矢印と円を灰色にするのにも使う。
export function staleSince(geo: GeolocationState): number | null {
  if (geo.status !== "error" || geo.reason === "denied") return null;
  return geo.lastPosition?.timestamp ?? null;
}

const MINUTE_MS = 60_000;
const HOUR_MS = 60 * MINUTE_MS;

// 「○分前の位置」の文言。1 分未満は「1分以内の位置」、1 時間以上は「○時間前の位置」。
// 端末の時計が位置の時刻より遅れていても（差が負でも）、1 分以内とする。
export function staleLabel(since: number, now: number): string {
  const elapsed = now - since;
  if (elapsed < MINUTE_MS) return "1分以内の位置";
  if (elapsed < HOUR_MS) return `${Math.floor(elapsed / MINUTE_MS)}分前の位置`;
  return `${Math.floor(elapsed / HOUR_MS)}時間前の位置`;
}
