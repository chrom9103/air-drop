"use client";

import dynamic from "next/dynamic";
import { Suspense } from "react";
import { MapOverlays } from "./map-overlays";

// MapLibre は window に触るので、サーバーでは描かない（docs/frontend.md）。
const MapView = dynamic(() => import("./map-view"), { ssr: false });

type MapScreenProps = {
  // 401 unauthorized が返ったら呼ぶ（A2 のログインへ戻す）。
  onLoginRequired: () => void;
  // 403 nickname_required・guidelines_required が返ったら呼ぶ（A4 を出す）。
  onOnboardingRequired: () => void;
  // 設定（D3）でログアウトを押した。
  onSignOut: () => void;
  // 設定（D3）でアカウントを削除できた。
  onAccountDeleted: () => void;
};

// 地図の画面（B1）。光の粒（FE-07）、O2 タンク（FE-08）などは、ここに重ねていく。
export function MapScreen({
  onLoginRequired,
  onOnboardingRequired,
  onSignOut,
  onAccountDeleted,
}: MapScreenProps) {
  return (
    <MapView>
      <Suspense fallback={null}>
        <MapOverlays
          onLoginRequired={onLoginRequired}
          onOnboardingRequired={onOnboardingRequired}
          onSignOut={onSignOut}
          onAccountDeleted={onAccountDeleted}
        />
      </Suspense>
    </MapView>
  );
}
