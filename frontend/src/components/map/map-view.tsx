"use client";

import { Map as MapLibreMap } from "maplibre-gl";
import "maplibre-gl/dist/maplibre-gl.css";
import { useEffect, useRef } from "react";
import {
  FALLBACK_CENTER,
  FALLBACK_ZOOM,
  MAP_STYLE_URL,
} from "@/lib/map/config";
import { MapAttribution } from "./map-attribution";

// MapLibre の地図（B1）。window に触るので、map-screen.tsx から ssr: false で読み込む。
// 回転と傾きはできないようにして、北を常に上にする（現在地の矢印の向きを分かりやすくするため）。
// 出典表記は MapLibre の表記を使わず、MapAttribution で下端の中央に出す。
export default function MapView() {
  const containerRef = useRef<HTMLDivElement>(null);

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

    return () => map.remove();
  }, []);

  return (
    <div className="fixed inset-0">
      <div ref={containerRef} className="size-full" />
      <MapAttribution />
    </div>
  );
}
