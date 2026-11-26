import type { GeoJSONSource, Map as MapLibreMap } from "maplibre-gl";
import type { GeoPosition } from "@/lib/geolocation/state";
import { RANGE_RADIUS_M } from "@/lib/map/config";
import { circleRing } from "@/lib/map/location";

// 現在地のまわりの 2 つの円（visual-design.md 2.2・3.2）。
// - 誤差の円：#0E7490 で塗り、不透明度 12%、線なし。
// - 25m の円：#0E7490・2px の点線（線 6px・間隔 4px）、塗りなし。
// - 現在地を更新できず直前の位置を出しているときは、どちらも灰色 #5A6478 にする（FE-18）。
const PRIMARY = "#0e7490";
const STALE = "#5a6478";
const RANGE_LAYER = "location-range";
const ACCURACY_SOURCE = "location-accuracy";
const RANGE_SOURCE = "location-range";

// キャンパスの幕（campus-layer.ts）は、このレイヤーより下に入れる。
export const FIRST_LOCATION_LAYER = "location-accuracy";

function empty() {
  return { type: "FeatureCollection" as const, features: [] };
}

// スタイルを読み終えたときに一度だけ呼ぶ。最初は何も描かない。
export function addLocationLayers(map: MapLibreMap) {
  map.addSource(ACCURACY_SOURCE, { type: "geojson", data: empty() });
  map.addSource(RANGE_SOURCE, { type: "geojson", data: empty() });
  map.addLayer({
    id: FIRST_LOCATION_LAYER,
    type: "fill",
    source: ACCURACY_SOURCE,
    paint: { "fill-color": PRIMARY, "fill-opacity": 0.12 },
  });
  map.addLayer({
    id: RANGE_LAYER,
    type: "line",
    source: RANGE_SOURCE,
    paint: {
      "line-color": PRIMARY,
      "line-width": 2,
      "line-dasharray": [3, 2],
    },
  });
}

// 円を現在地に合わせて描き直す。position が null なら消す。stale なら灰色にする。
export function setLocationCircles(
  map: MapLibreMap,
  position: GeoPosition | null,
  stale: boolean,
) {
  const accuracy = map.getSource<GeoJSONSource>(ACCURACY_SOURCE);
  const range = map.getSource<GeoJSONSource>(RANGE_SOURCE);
  if (!accuracy || !range) return;
  const color = stale ? STALE : PRIMARY;
  map.setPaintProperty(FIRST_LOCATION_LAYER, "fill-color", color);
  map.setPaintProperty(RANGE_LAYER, "line-color", color);
  if (!position) {
    accuracy.setData(empty());
    range.setData(empty());
    return;
  }
  const center: [number, number] = [position.lng, position.lat];
  accuracy.setData(circle(center, position.accuracyM));
  range.setData(circle(center, RANGE_RADIUS_M));
}

function circle(center: [number, number], radiusM: number) {
  return {
    type: "Feature" as const,
    properties: {},
    geometry: {
      type: "Polygon" as const,
      coordinates: [circleRing(center, radiusM)],
    },
  };
}
