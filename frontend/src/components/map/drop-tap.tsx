"use client";

import type { MapMouseEvent } from "maplibre-gl";
import { useEffect, useRef } from "react";
import { nearestMarkerId, TAP_HALF_SIZE_PX } from "@/lib/map/tap";
import { useMapContext } from "./map-context";
import { MARKER_LAYER, setSelectedMarker } from "./markers-layer";

type Props = {
  // 粒のタップを受けるか。C1（入力・プレビュー）を開いている間は受けない
  // （書いている途中に地図をさわってキーボードを閉じようとしたときに、誤って開かないように）。
  enabled: boolean;
  // いま開いている粒（?drop=<id>）。輪を付ける。
  selectedId: string | null;
  // タップした粒を開く（?drop=<id>）。中身（B2〜B4）は FE-09 で出す。
  onOpen: (id: string) => void;
};

// 光の粒のタップ（FE-07）。タップした点のまわり 44px の四角にかかる粒のうち、いちばん近い粒を開く。
// 見た目が小さくても、タップできる範囲は 44px になる（requirements.md 3.1）。
// 粒は地図のレイヤーなので、キーボードや読み上げ機能では選べない。D2 の一覧（FE-16）から開ける道で補う。
export function DropTap({ enabled, selectedId, onOpen }: Props) {
  const { map } = useMapContext();
  const onOpenRef = useRef(onOpen);

  useEffect(() => {
    onOpenRef.current = onOpen;
  }, [onOpen]);

  useEffect(() => {
    if (!map) return;
    setSelectedMarker(map, selectedId);
  }, [map, selectedId]);

  useEffect(() => {
    if (!map || !enabled) return;

    function hitAt(e: MapMouseEvent): string | null {
      if (!map) return null;
      const { x, y } = e.point;
      const h = TAP_HALF_SIZE_PX;
      const features = map.queryRenderedFeatures(
        [
          [x - h, y - h],
          [x + h, y + h],
        ],
        { layers: [MARKER_LAYER] },
      );
      const candidates = features.flatMap((f) => {
        const id: unknown = f.properties?.id;
        if (typeof id !== "string" || f.geometry.type !== "Point") return [];
        const [lng, lat] = f.geometry.coordinates;
        const p = map.project([lng, lat]);
        return [{ id, x: p.x, y: p.y }];
      });
      return nearestMarkerId(e.point, candidates);
    }

    function onClick(e: MapMouseEvent) {
      const id = hitAt(e);
      if (id) onOpenRef.current(id);
    }

    // マウスのときは、粒の上でカーソルを指の形にする。
    function onMouseMove(e: MapMouseEvent) {
      if (!map) return;
      map.getCanvas().style.cursor = hitAt(e) ? "pointer" : "";
    }

    map.on("click", onClick);
    map.on("mousemove", onMouseMove);
    return () => {
      map.off("click", onClick);
      map.off("mousemove", onMouseMove);
      map.getCanvas().style.cursor = "";
    };
  }, [map, enabled]);

  return null;
}
