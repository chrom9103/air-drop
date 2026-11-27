// D2 の「地図で見る」で、粒へ地図を動かすときのカメラ（FE-16）。MapLibre に依存しないので、node のテストで確かめる。
// 位置はぼかした位置（display_position・drop_markers）だけを使う。それでも位置なので console に出さない。

import type { LatLng } from "./geo";

export type ViewOnMapCamera = {
  center: [lng: number, lat: number];
  zoom: number;
  // 中心からのずれ（px）。負の y で、粒を画面の中央より上に置く（MapLibre の easeTo の offset）。
  offset: [x: number, y: number];
};

// to を、画面の上から topRatio の高さに置くカメラ。拡大率は、いまと minZoom の大きいほう。
export function viewOnMapCamera(
  to: LatLng,
  currentZoom: number,
  mapHeightPx: number,
  minZoom: number,
  topRatio: number,
): ViewOnMapCamera {
  return {
    center: [to.lng, to.lat],
    zoom: Math.max(currentZoom, minZoom),
    offset: [0, Math.round(mapHeightPx * (topRatio - 0.5))],
  };
}
