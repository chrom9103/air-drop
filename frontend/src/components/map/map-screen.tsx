"use client";

import dynamic from "next/dynamic";

// MapLibre は window に触るので、サーバーでは描かない（docs/frontend.md）。
const MapView = dynamic(() => import("./map-view"), { ssr: false });

// 地図の画面（B1）。光の粒（FE-07）、O2 タンク（FE-08）、投稿ボタン（FE-11）などは、ここに重ねていく。
export function MapScreen() {
  return <MapView />;
}
