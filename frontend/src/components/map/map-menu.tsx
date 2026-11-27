"use client";

import { SettingsIcon } from "@/components/ui/icons";
import { MAP_MENU_TOP_PX } from "@/lib/map/config";

// 導線は地図に 1 つだけなので、固定の ID にする。
const LOGO_GRADIENT_ID = "map-menu-logo";

type Props = {
  onOpenPicked: () => void;
  onOpenMine: () => void;
  onOpenSettings: () => void;
};

// 地図（B1）の上部の導線（デザインキャンバス「B1 地図（メイン）」。並びは仮）。
// 左にロゴ、右に一覧などへのボタンを白い札にまとめる。上端から 16px、高さ 44px。
// 押した方のタブで一覧を開く。「自分のDrop」の右の歯車で、設定（D3）を開く。
export function MapMenu({ onOpenPicked, onOpenMine, onOpenSettings }: Props) {
  return (
    <nav
      aria-label="メニュー"
      className="pointer-events-none fixed inset-x-4 z-10 mx-auto flex max-w-lg items-center justify-between gap-2"
      style={{ top: `max(${MAP_MENU_TOP_PX}px, env(safe-area-inset-top))` }}
    >
      <div className="pointer-events-auto flex size-11 items-center justify-center rounded-full border border-line bg-white shadow-float">
        <svg width="26" height="26" viewBox="0 0 120 120" role="img">
          <title>AirDrop</title>
          <defs>
            <linearGradient
              id={LOGO_GRADIENT_ID}
              x1="0.2"
              y1="0"
              x2="0.8"
              y2="1"
            >
              <stop offset="0" stopColor="var(--color-drop)" />
              <stop offset="1" stopColor="var(--color-accent)" />
            </linearGradient>
          </defs>
          <path
            d="M60 10 C60 10 30 46 30 68 A30 30 0 0 0 90 68 C90 46 60 10 60 10 Z"
            fill="none"
            stroke={`url(#${LOGO_GRADIENT_ID})`}
            strokeWidth="10"
            strokeLinejoin="round"
          />
        </svg>
      </div>
      <div className="pointer-events-auto flex h-11 items-center gap-1 rounded-full border border-line bg-white px-1 shadow-float">
        <button
          type="button"
          onClick={onOpenPicked}
          className="h-11 cursor-pointer bg-transparent px-3 text-[13px] font-medium text-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
        >
          拾ったDrop
        </button>
        <button
          type="button"
          onClick={onOpenMine}
          className="h-11 cursor-pointer bg-transparent px-3 text-[13px] font-medium text-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
        >
          自分のDrop
        </button>
        <button
          type="button"
          aria-label="設定"
          onClick={onOpenSettings}
          className="flex size-11 cursor-pointer items-center justify-center bg-transparent text-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
        >
          <SettingsIcon />
        </button>
      </div>
    </nav>
  );
}
