"use client";

import type { Map as MapLibreMap } from "maplibre-gl";
import { createContext, useContext } from "react";
import type { CampusBoundary } from "@/lib/map/campus";
import type { MarkerHoldRequest } from "@/lib/map/marker-hold";
import type { VisibleMarker } from "@/lib/map/markers";

export type MapContextValue = {
  // スタイルを読み終えた地図。それまでは null。
  map: MapLibreMap | null;
  // キャンパスの境界。読めていなければ null。
  campus: CampusBoundary | null;
  // 画面に出している光の粒。最初の読み込みが終わるまでは null。
  markers: VisibleMarker[] | null;
  // 光の粒の全件の読み込みに、最後に失敗したか。reloadMarkers で読み直す（地図のエラーの帯、FE-18）。
  markersFailed: boolean;
  reloadMarkers: () => void;
  // 地図の上のボタン（「現在地へ」）を隠す。C1 のプレビュー（P2）の間に使う。
  setControlsHidden: (hidden: boolean) => void;
  // 地図のレイヤーに出さない粒を決める（落とす演出の間。lib/map/marker-hold.ts）。markers には影響しない。
  setMarkerHold: (request: MarkerHoldRequest) => void;
};

const MapContext = createContext<MapContextValue>({
  map: null,
  campus: null,
  markers: null,
  markersFailed: false,
  reloadMarkers: () => {},
  setControlsHidden: () => {},
  setMarkerHold: () => {},
});

export const MapProvider = MapContext.Provider;

// 地図の上に重ねる部品（C1、B2〜B4 など）から、地図・キャンパスの境界・光の粒を使う。MapView の中でだけ値が入る。
export function useMapContext(): MapContextValue {
  return useContext(MapContext);
}
