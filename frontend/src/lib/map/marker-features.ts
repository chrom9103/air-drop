// 光の粒を地図のソース（GeoJSON）にする（FE-07）。MapLibre に依存しないので、node のテストで確かめる。

import type { VisibleMarker } from "./markers";

export type MarkerFeatureProperties = {
  id: string;
  stage: number;
  // 重なり順。大きいほど上に描く（circle-sort-key）。
  // 残り寿命が短い粒ほど上にする（大きい粒が小さい粒を隠さないように。visual-design.md 3.1）。
  sort: number;
};

export type MarkerFeatureCollection = {
  type: "FeatureCollection";
  features: {
    type: "Feature";
    id?: string;
    properties: MarkerFeatureProperties;
    geometry: { type: "Point"; coordinates: [number, number] };
  }[];
};

export function toMarkerFeatures(
  markers: readonly VisibleMarker[],
): MarkerFeatureCollection {
  return {
    type: "FeatureCollection",
    features: markers.map((m) => ({
      type: "Feature",
      properties: {
        id: m.id,
        stage: m.stage,
        // 期限が早いほど大きくする。秒にして、数を小さく保つ。
        sort: -Math.floor(m.expiresAt / 1000),
      },
      geometry: { type: "Point", coordinates: [m.lng, m.lat] },
    })),
  };
}

// 地図に描く内容が変わったかを見るための鍵。段階・位置・重なり順のどれかが変わったら変わる。
// 30 秒ごとの見直しで何も変わらなければ、ソースを書き直さない（電池のため）。
export function markersKey(markers: readonly VisibleMarker[]): string {
  return markers
    .map((m) => `${m.id}:${m.stage}:${m.lat}:${m.lng}:${m.expiresAt}`)
    .sort()
    .join("|");
}
