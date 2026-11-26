"use client";

import type { ReactNode } from "react";
import { useMapContext } from "@/components/map/map-context";
import { OfflineIcon } from "@/components/ui/icons";
import { Notice, NoticeAction } from "@/components/ui/notice";
import { useGeolocation } from "@/hooks/use-geolocation";
import { useNow } from "@/hooks/use-now";
import { useOnline } from "@/hooks/use-online";
import { mapBandMessage, placeInputMessage } from "@/lib/location/action-block";
import { MAX_ACCURACY_M } from "@/lib/location/config";
import { mapStatus, staleLabel } from "@/lib/location/map-status";
import { boundsOf } from "@/lib/map/campus";
import {
  CAMPUS_FIT_PADDING_PX,
  MAP_MENU_TOP_PX,
  MAP_STATUS_TOP_PX,
  MARKER_TICK_MS,
} from "@/lib/map/config";

type Props = {
  // C1 の入力（?sheet=post）を開いているか。帯の本文の頭に「書くことはできます。」を付ける。
  posting: boolean;
};

// 画面の上端からの位置。上部の導線の下に出す。ノッチのある端末では、導線と同じだけ下げる。
const TOP = `calc(max(${MAP_MENU_TOP_PX}px, env(safe-area-inset-top)) + ${MAP_STATUS_TOP_PX - MAP_MENU_TOP_PX}px)`;

// 地図（B1）の上の状態の表示（FE-18、docs/pages/states.md、デザインキャンバス「FE-18 状態の一覧」）。
// 帯（警告・エラー）か白い札を 1 つだけ出す（何を出すかは lib/location/map-status.ts）。
// 帯は閉じられない。状態が直ったら消し、直ったことの知らせは出さない。
// 出すのは地図と C1 の入力のときだけ。P2 と Drop のシート（B2〜B4）は、それぞれの画面で理由を出すので、呼び出し側で隠す。
export function MapStatusView({ posting }: Props) {
  const geo = useGeolocation(true);
  const online = useOnline();
  const { map, campus, markersFailed, reloadMarkers } = useMapContext();
  const now = useNow(MARKER_TICK_MS);

  const status = mapStatus({
    geo,
    campus,
    online,
    maxAccuracyM: MAX_ACCURACY_M,
    markersFailed,
  });
  if (!status) return null;

  const position = "fixed inset-x-4 z-10 mx-auto max-w-lg shadow-float";

  switch (status.kind) {
    case "warning": {
      const { block } = status;
      const message = posting
        ? placeInputMessage(block)
        : mapBandMessage(block);
      return (
        <Notice
          kind="warning"
          title={message.title}
          icon={block.kind === "offline" ? OfflineIcon : undefined}
          action={
            block.kind === "out_of_campus" && map && campus ? (
              <NoticeAction
                onClick={() =>
                  map.fitBounds(boundsOf(campus), {
                    padding: CAMPUS_FIT_PADDING_PX,
                  })
                }
              >
                キャンパスを表示
              </NoticeAction>
            ) : undefined
          }
          className={position}
          style={{ top: TOP }}
        >
          {message.body}
        </Notice>
      );
    }
    case "markers_failed":
      return (
        <Notice
          kind="error"
          title="光の粒を読み込めませんでした"
          action={
            <NoticeAction onClick={reloadMarkers}>
              もう一度読み込む
            </NoticeAction>
          }
          className={position}
          style={{ top: TOP }}
        />
      );
    case "locating":
      return <Pill>現在地を探しています…</Pill>;
    case "stale":
      return (
        <Pill stale>
          現在地を更新できません（{staleLabel(status.since, now)}）
        </Pill>
      );
  }
}

type PillProps = {
  // 灰色の矢印を添える（直前の位置で表示しているとき）。
  stale?: boolean;
  children: ReactNode;
};

// 白い札（デザインキャンバス「E 現在地を更新できない」）。操作を止めないとき・待てば済むときに使う。
function Pill({ stale = false, children }: PillProps) {
  return (
    <p
      role="status"
      className="fixed inset-x-4 z-10 m-0 mx-auto flex w-fit max-w-[calc(100%-2rem)] items-center gap-2 rounded-[18px] border border-line bg-white px-3.5 py-2 text-[13px] text-ink shadow-float"
      style={{ top: TOP }}
    >
      {stale && (
        <svg
          width="12"
          height="14"
          viewBox="-10 -13 20 25"
          aria-hidden="true"
          className="shrink-0"
        >
          <path d="M0 -12 L9 10 L0 5 L-9 10 Z" fill="var(--color-ink-sub)" />
        </svg>
      )}
      {children}
    </p>
  );
}
