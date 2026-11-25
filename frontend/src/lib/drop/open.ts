// ?drop=<id> を開いたときに、まず何をするかを決める（B2〜B4、FE-09、docs/pages/map.md）。
// React やブラウザに依存しないので、node のテストで確かめる。

import type { ActionBlock } from "@/lib/location/action-block";
import type { GeoPosition } from "@/lib/geolocation/state";
import { distanceM, isWithinCatchRange } from "@/lib/map/geo";
import type { DropMarker } from "@/lib/map/markers";

// GET が 404 だったとき（拾っていない他人の Drop）に出すもの。
export type NotCaughtView =
  // 遠い（B2。おおよその距離と方角）。
  | "far"
  // 25m 以内だが、拾えない理由がある（誤差・オフライン・キャンパス外）。理由が消えたら「拾う」を出す。
  | "blocked"
  // 位置がないので、距離と方角が分からない。
  | "no_position"
  // 粒が一覧にない（期限切れ・非表示など）。「このDropは空気に溶けました」。
  | "gone";

export type OpenPlan =
  // 粒の一覧を読み終えていない。待つ。
  | { kind: "wait" }
  // 25m（＋誤差）以内で、拾える。POST /catch を呼ぶ（B3）。
  | { kind: "catch" }
  // 拾えない、または遠い。GET を呼び、200 なら B4、404 なら notCaught を出す。
  // すでに拾った Drop や自分の Drop は、遠くても中身を読めるため。
  | { kind: "fetch"; notCaught: NotCaughtView };

export type OpenInput = {
  // 画面に出している粒の一覧。読み終えていなければ null。
  markers: readonly DropMarker[] | null;
  id: string;
  // 地図に出している現在地。なければ null。
  position: Pick<GeoPosition, "lat" | "lng" | "accuracyM"> | null;
  // 拾えない理由（lib/location/action-block.ts）。
  block: ActionBlock | null;
};

export function planOpen({
  markers,
  id,
  position,
  block,
}: OpenInput): OpenPlan {
  if (markers === null) return { kind: "wait" };
  const marker = markers.find((m) => m.id === id);
  // 一覧にない粒は、位置が分からないので、距離では判断できない。
  if (!marker) return { kind: "fetch", notCaught: "gone" };
  if (!position) return { kind: "fetch", notCaught: "no_position" };
  const near = isWithinCatchRange(
    distanceM(position, marker),
    position.accuracyM,
  );
  if (!near) return { kind: "fetch", notCaught: "far" };
  if (block) return { kind: "fetch", notCaught: "blocked" };
  return { kind: "catch" };
}
