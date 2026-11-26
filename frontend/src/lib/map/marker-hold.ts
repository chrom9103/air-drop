// 落とす演出（C2、FE-14）の間に、地図のレイヤーに出さない粒を決める。
// Realtime の追加と POST /v1/drops の応答は、どちらが先に届くか決まっていない。
// 粒が先に届くと、しずくが着地する前に地図に粒が出てしまうので、送っている間に増えた粒はいったん出さない。
// 応答で自分の粒の ID が分かったら、その粒だけを演出（DOM の粒）に回し、ほかの粒はその場で出す。

import type { VisibleMarker } from "./markers";

export type MarkerHold =
  // 何も止めない。
  | { kind: "none" }
  // 送っている間。known（送り始めたときに出ていた粒）にない粒を出さない。
  | { kind: "new"; known: ReadonlySet<string> }
  // 演出の間。id の粒だけを出さない。
  | { kind: "one"; id: string };

// 呼び出し側（地図の上の部品）が頼む形。"new" の known は、地図の側で、いまの一覧から作る。
export type MarkerHoldRequest =
  { kind: "none" } | { kind: "new" } | { kind: "one"; id: string };

export const NO_HOLD: MarkerHold = { kind: "none" };

export function toMarkerHold(
  request: MarkerHoldRequest,
  current: readonly VisibleMarker[],
): MarkerHold {
  switch (request.kind) {
    case "none":
      return NO_HOLD;
    case "new":
      return { kind: "new", known: new Set(current.map((m) => m.id)) };
    case "one":
      return request;
  }
}

// レイヤーに出す粒。
export function heldMarkers(
  markers: VisibleMarker[],
  hold: MarkerHold,
): VisibleMarker[] {
  switch (hold.kind) {
    case "none":
      return markers;
    case "new":
      return markers.filter((m) => hold.known.has(m.id));
    case "one":
      return markers.filter((m) => m.id !== hold.id);
  }
}
