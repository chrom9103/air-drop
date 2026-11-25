"use client";

import type { Map as MapLibreMap } from "maplibre-gl";
import { useEffect, useRef } from "react";
import { markersKey, toMarkerFeatures } from "@/lib/map/marker-features";
import type { VisibleMarker } from "@/lib/map/markers";
import { setMarkerFeatures } from "./markers-layer";

type Props = {
  // スタイルを読み終えて、光の粒のレイヤーを足した地図。それまでは null。
  map: MapLibreMap | null;
  // 画面に出す粒（useDropMarkers）。
  markers: VisibleMarker[];
};

// 地図の上の光の粒（FE-07）。一覧は MapView が useDropMarkers で読み、Realtime で最新に保つ。
// 描く内容（段階・位置・重なり順）が変わったときだけ、ソースを書き直す（30 秒ごとの見直しで何も変わらなければ書き直さない）。
export function DropMarkers({ map, markers }: Props) {
  const key = markersKey(markers);
  const latestRef = useRef(markers);

  useEffect(() => {
    latestRef.current = markers;
  }, [markers]);

  // 上の effect のあとに走るので、latestRef は最新の一覧を指している。
  useEffect(() => {
    if (map) setMarkerFeatures(map, toMarkerFeatures(latestRef.current));
  }, [map, key]);

  return null;
}
