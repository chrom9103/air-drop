import type { Map as MapLibreMap } from "maplibre-gl";
import {
  boundsOf,
  type CampusBoundary,
  expandBounds,
  outsideMask,
} from "@/lib/map/campus";
import {
  CAMPUS_FIT_PADDING_PX,
  MAX_BOUNDS_MARGIN_M,
  OUTSIDE_MASK_COLOR,
  OUTSIDE_MASK_OPACITY,
} from "@/lib/map/config";
import { FIRST_LOCATION_LAYER } from "./location-layer";

const SOURCE_ID = "campus-outside";
const LAYER_ID = "campus-outside";

// キャンパスの境界を地図に反映する（FE-06）。スタイルを読み終えてから呼ぶ。
// - 境界全体が入るように表示し、動かせる範囲を境界のまわりに限る。
// - キャンパスの外側に白い幕を重ねて薄くする。地名なども薄くするため、スタイルのレイヤーより上に足す。
//   現在地の円（location-layer.ts）は幕より上にする。境界を読む前に円を足していることがあるので、円の下に入れる。
//   光の粒（FE-07）など、あとから足すレイヤーは幕より上になる。境界線は出さない（visual-design.md 1 章）。
export function showCampus(map: MapLibreMap, boundary: CampusBoundary) {
  const bounds = boundsOf(boundary);
  map.fitBounds(bounds, { padding: CAMPUS_FIT_PADDING_PX, animate: false });
  map.setMaxBounds(expandBounds(bounds, MAX_BOUNDS_MARGIN_M));

  map.addSource(SOURCE_ID, {
    type: "geojson",
    data: { type: "Feature", properties: {}, geometry: outsideMask(boundary) },
  });
  map.addLayer(
    {
      id: LAYER_ID,
      type: "fill",
      source: SOURCE_ID,
      paint: {
        "fill-color": OUTSIDE_MASK_COLOR,
        "fill-opacity": OUTSIDE_MASK_OPACITY,
      },
    },
    map.getLayer(FIRST_LOCATION_LAYER) ? FIRST_LOCATION_LAYER : undefined,
  );
}
