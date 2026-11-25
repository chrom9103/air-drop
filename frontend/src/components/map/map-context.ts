"use client";

import type { Map as MapLibreMap } from "maplibre-gl";
import { createContext, useContext } from "react";
import type { CampusBoundary } from "@/lib/map/campus";

export type MapContextValue = {
  // スタイルを読み終えた地図。それまでは null。
  map: MapLibreMap | null;
  // キャンパスの境界。読めていなければ null。
  campus: CampusBoundary | null;
};

const MapContext = createContext<MapContextValue>({ map: null, campus: null });

export const MapProvider = MapContext.Provider;

// 地図の上に重ねる部品（C1 など）から、地図とキャンパスの境界を使う。MapView の中でだけ値が入る。
export function useMapContext(): MapContextValue {
  return useContext(MapContext);
}
