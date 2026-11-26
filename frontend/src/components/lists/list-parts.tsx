// 一覧（D1・D2）で共通に使う部品（デザインキャンバス「D1・D2 の共通の部品」「読み込み中」「行の状態（正常系以外）」）。

import type { ReactNode } from "react";
import { AlertIcon, DropletIcon } from "@/components/ui/icons";
import type { MarkerStage } from "@/lib/map/markers";

// 段階ごとの半径（viewBox 32 の中）と塗りの不透明度。地図の光の粒の 4 段階と同じ比（visual-design.md 3.1）。
const STAGE_RADIUS = [5, 8, 11, 13] as const;
const STAGE_FILL_OPACITY = [0.45, 0.65, 0.85, 1] as const;

// 行の左の、残り寿命の印。残り寿命は文字でも出すので、読み上げない。
export function StageIcon({ stage }: { stage: MarkerStage }) {
  return (
    <svg
      width="32"
      height="32"
      viewBox="0 0 32 32"
      aria-hidden="true"
      className="shrink-0"
    >
      <circle
        cx="16"
        cy="16"
        r={STAGE_RADIUS[stage]}
        fill="var(--color-drop)"
        fillOpacity={STAGE_FILL_OPACITY[stage]}
        stroke="var(--color-drop)"
        strokeWidth="1.5"
      />
    </svg>
  );
}

// 25m 以内（in_range が true）の札。
export function InRangeBadge() {
  return (
    <span className="rounded-xl bg-primary/12 px-2.5 py-0.5 text-xs font-bold text-primary">
      25m以内
    </span>
  );
}

// 行のすぐ下に出すエラーの文（帯にしない）。
export function RowAlert({ children }: { children: ReactNode }) {
  return (
    <p
      role="alert"
      className="m-0 flex items-center gap-1.5 text-xs text-error"
    >
      <AlertIcon size={14} className="shrink-0" />
      {children}
    </p>
  );
}

const SKELETON_WIDTHS = [
  ["78%", "44%"],
  ["62%", "38%"],
  ["70%", "50%"],
] as const;

// 読み込み中。行の形の灰色の箱を 3 つ。読み上げには、見出しの「読み込んでいます…」で伝える。
export function ListSkeleton() {
  return (
    <ul
      aria-hidden="true"
      className="-mx-4 m-0 list-none border-t border-divider p-0"
    >
      {SKELETON_WIDTHS.map(([title, sub]) => (
        <li
          key={title}
          className="grid grid-cols-[32px_minmax(0,1fr)_44px] items-center gap-3 border-b border-divider px-4 py-3.5"
        >
          <div className="size-8 rounded-full bg-divider" />
          <div className="flex flex-col gap-2">
            <div
              className="h-3.5 rounded-full bg-divider"
              style={{ width: title }}
            />
            <div
              className="h-2.5 rounded-full bg-divider/60"
              style={{ width: sub }}
            />
          </div>
          <div className="size-6 justify-self-center rounded-full bg-divider/60" />
        </li>
      ))}
    </ul>
  );
}

type EmptyProps = {
  title: string;
  children: ReactNode;
  // 主な操作（「Dropを置く」など）。
  action: ReactNode;
};

// 一覧が空のとき。
export function ListEmpty({ title, children, action }: EmptyProps) {
  return (
    <div className="flex flex-col items-center gap-2.5 px-4 py-10 text-center">
      <DropletIcon className="text-line" />
      <p className="m-0 text-base font-bold">{title}</p>
      <p className="m-0 text-[13px] leading-[1.6] text-ink-sub">{children}</p>
      <div className="mt-2">{action}</div>
    </div>
  );
}
