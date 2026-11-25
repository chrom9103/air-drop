import type { GeoJSONSource, Map as MapLibreMap } from "maplibre-gl";
import type { MarkerFeatureCollection } from "@/lib/map/marker-features";

// 光の粒のレイヤー（visual-design.md 3.1）。
//
// | 段階 | 残り寿命   | 直径 | 塗りの不透明度 | 光 |
// | 0    | 3 時間未満 | 10px | 45%  | なし |
// | 1    | 3〜24 時間 | 16px | 65%  | なし |
// | 2    | 1〜3 日    | 22px | 85%  | なし |
// | 3    | 3〜7 日    | 28px | 100% | 直径 56px |
//
// - 色はすべて #0891B2。縁取りは #0891B2・1.5px・100%。
// - 光は、放射状のグラデーション（中心 55%、外側 0%）の代わりに、circle-blur: 1 の円で近似する
//   （中心だけが指定の不透明度で、外へ向かって薄くなる。厳密なグラデーションとは少し違う。推定）。
// - 大きさは拡大率に関係なく、仕様の px のまま描く。
// - 光は動かさない（M2）。
const DROP = "#0891b2";
const SOURCE_ID = "drop-markers";
export const MARKER_LAYER = "drop-markers";
const GLOW_LAYER = "drop-markers-glow";

function empty(): MarkerFeatureCollection {
  return { type: "FeatureCollection", features: [] };
}

// スタイルを読み終えて、現在地の円（location-layer.ts）を足したあとに一度だけ呼ぶ。
// 粒は現在地の円より上に描く（誤差の円の塗りで粒の色がにごらないように）。現在地の矢印は DOM なので、さらに上に出る。
export function addMarkerLayers(map: MapLibreMap) {
  map.addSource(SOURCE_ID, { type: "geojson", data: empty() });
  map.addLayer({
    id: GLOW_LAYER,
    type: "circle",
    source: SOURCE_ID,
    filter: ["==", ["get", "stage"], 3],
    paint: {
      "circle-radius": 28,
      "circle-color": DROP,
      "circle-opacity": 0.55,
      "circle-blur": 1,
    },
  });
  map.addLayer({
    id: MARKER_LAYER,
    type: "circle",
    source: SOURCE_ID,
    layout: { "circle-sort-key": ["get", "sort"] },
    paint: {
      // 半径（直径の半分）。縁取りは半径の外側に描かれるので、見た目の直径は縁取りの分だけ大きい。
      "circle-radius": ["match", ["get", "stage"], 0, 5, 1, 8, 2, 11, 14],
      "circle-color": DROP,
      "circle-opacity": [
        "match",
        ["get", "stage"],
        0,
        0.45,
        1,
        0.65,
        2,
        0.85,
        1,
      ],
      "circle-stroke-color": DROP,
      "circle-stroke-width": 1.5,
      "circle-stroke-opacity": 1,
    },
  });
}

export function setMarkerFeatures(
  map: MapLibreMap,
  data: MarkerFeatureCollection,
) {
  map.getSource<GeoJSONSource>(SOURCE_ID)?.setData(data);
}
