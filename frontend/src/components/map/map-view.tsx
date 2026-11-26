"use client";

import { Map as MapLibreMap, setWorkerUrl } from "maplibre-gl";
import "maplibre-gl/dist/maplibre-gl.css";
import {
  type ReactNode,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { useDropMarkers } from "@/hooks/use-drop-markers";
import type { CampusBoundary } from "@/lib/map/campus";
import {
  FALLBACK_CENTER,
  FALLBACK_ZOOM,
  MAP_STYLE_URL,
} from "@/lib/map/config";
import { fetchCampusBoundary } from "@/lib/map/campus-api";
import {
  heldMarkers,
  type MarkerHold,
  type MarkerHoldRequest,
  NO_HOLD,
  toMarkerHold,
} from "@/lib/map/marker-hold";
import { showCampus } from "./campus-layer";
import { CurrentLocation } from "./current-location";
import { DropMarkers } from "./drop-markers";
import { addLocationLayers } from "./location-layer";
import { MapAttribution } from "./map-attribution";
import { MapProvider } from "./map-context";
import { addMarkerLayers } from "./markers-layer";

// MapLibre v6 は、自分のファイルの URL（import.meta.url）の隣にある maplibre-gl-worker.mjs を Worker として読む。
// Next.js がバンドルすると隣にそのファイルがなく、404 の HTML を読んで地図が出ないので、URL を渡す。
// new URL(..., import.meta.url) で参照したファイルは、Next.js が /_next/static/media/ に配信物としてコピーする。
// worker のファイルは、ほかのファイルを読み込まない 1 つのファイルなので、そのまま配信してよい。
setWorkerUrl(
  new URL(
    "../../../node_modules/maplibre-gl/dist/maplibre-gl-worker.mjs",
    import.meta.url,
  ).href,
);

// MapLibre の地図（B1）。window に触るので、map-screen.tsx から ssr: false で読み込む。
// 回転と傾きはできないようにして、北を常に上にする（現在地の矢印の向きを分かりやすくするため）。
// 出典表記は MapLibre の表記を使わず、MapAttribution で下端の中央に出す。
// children は地図の上に重ねる部品（投稿ボタン、C1 など）。useMapContext で地図とキャンパスの境界を使える。
export default function MapView({ children }: { children?: ReactNode }) {
  const containerRef = useRef<HTMLDivElement>(null);
  // スタイルを読み終えた地図と、読めたキャンパスの境界。現在地の表示（CurrentLocation）に渡す。
  const [loadedMap, setLoadedMap] = useState<MapLibreMap | null>(null);
  const [campus, setCampus] = useState<CampusBoundary | null>(null);
  const [controlsHidden, setControlsHidden] = useState(false);
  const {
    markers,
    loaded,
    failed: markersFailed,
    reload: reloadMarkers,
  } = useDropMarkers();
  // 落とす演出の間に、レイヤーに出さない粒（lib/map/marker-hold.ts）。
  const [hold, setHold] = useState<MarkerHold>(NO_HOLD);
  const markersRef = useRef(markers);
  useEffect(() => {
    markersRef.current = markers;
  }, [markers]);
  const setMarkerHold = useCallback((request: MarkerHoldRequest) => {
    setHold(toMarkerHold(request, markersRef.current));
  }, []);
  const layerMarkers = useMemo(
    () => heldMarkers(markers, hold),
    [markers, hold],
  );

  useEffect(() => {
    const container = containerRef.current;
    if (!container) return;

    const map = new MapLibreMap({
      container,
      style: MAP_STYLE_URL,
      center: FALLBACK_CENTER,
      zoom: FALLBACK_ZOOM,
      attributionControl: false,
      dragRotate: false,
      pitchWithRotate: false,
      touchPitch: false,
      maxPitch: 0,
    });
    map.touchZoomRotate.disableRotation();
    map.keyboard.disableRotation();

    // キャンパスの境界は、地図のスタイルと並行して読む。読めなければ、仮の中心のまま幕を出さない。
    const controller = new AbortController();
    const boundary = fetchCampusBoundary(controller.signal);
    map.once("load", () => {
      if (controller.signal.aborted) return;
      addLocationLayers(map);
      addMarkerLayers(map);
      setLoadedMap(map);
      void boundary.then((value) => {
        if (!value || controller.signal.aborted) return;
        showCampus(map, value);
        setCampus(value);
      });
    });

    return () => {
      controller.abort();
      setLoadedMap(null);
      setCampus(null);
      map.remove();
    };
  }, []);

  return (
    <MapProvider
      value={{
        map: loadedMap,
        campus,
        markers: loaded ? markers : null,
        markersFailed,
        reloadMarkers,
        setControlsHidden,
        setMarkerHold,
      }}
    >
      <div className="fixed inset-0">
        <div ref={containerRef} className="size-full" />
        <DropMarkers map={loadedMap} markers={layerMarkers} />
        <CurrentLocation
          map={loadedMap}
          boundary={campus}
          showButton={!controlsHidden}
        />
        <MapAttribution />
      </div>
      {children}
    </MapProvider>
  );
}
