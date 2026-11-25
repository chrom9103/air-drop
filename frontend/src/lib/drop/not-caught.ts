// 拾っていない他人の Drop の表示を、いまの粒・位置・拾えない理由から決める（B2 など、FE-09）。
// シートの見出しと本文の両方をここから作り、食い違わないようにする（開いたまま歩いたり、粒が消えたりしても）。
// React やブラウザに依存しないので、node のテストで確かめる。

import type { GeoPosition } from "@/lib/geolocation/state";
import type { ActionBlock } from "@/lib/location/action-block";
import { distanceM, isWithinCatchRange } from "@/lib/map/geo";
import type { DropMarker } from "@/lib/map/markers";

type Position = Pick<GeoPosition, "lat" | "lng" | "accuracyM">;

export type NotCaughtLive =
  // 一覧から消えた（期限切れ・非表示）。「このDropは空気に溶けました」。
  | { kind: "gone" }
  // 25m（＋誤差）以内で、拾えない理由もない。「拾う」を出す。
  | { kind: "catchable"; position: Position }
  // 遠い（B2）。距離と方角を出す。
  | { kind: "far"; position: Position; marker: DropMarker }
  // 25m 以内か位置がなく、拾えない理由がある。理由を出す。
  | { kind: "blocked"; block: ActionBlock }
  // 位置がない（理由も分からない）。
  | { kind: "no_position" };

export function notCaughtView(
  marker: DropMarker | null,
  position: Position | null,
  block: ActionBlock | null,
): NotCaughtLive {
  if (!marker) return { kind: "gone" };
  if (position) {
    const near = isWithinCatchRange(
      distanceM(position, marker),
      position.accuracyM,
    );
    if (!near) return { kind: "far", position, marker };
    if (!block) return { kind: "catchable", position };
  }
  if (block) return { kind: "blocked", block };
  return { kind: "no_position" };
}

// 見出し（案）。
export function notCaughtTitle(view: NotCaughtLive): string {
  switch (view.kind) {
    case "catchable":
      return "近くのDrop";
    case "far":
      return "まだ遠いDrop";
    case "blocked":
      return "いまは拾えません";
    default:
      return "Drop";
  }
}
