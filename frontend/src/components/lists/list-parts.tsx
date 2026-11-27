"use client";

// 一覧（D1・D2）で共通に使う部品（デザインキャンバス「D1・D2 の共通の部品」「読み込み中」「行の状態（正常系以外）」）。

import { motion } from "motion/react";
import type { ReactNode } from "react";
import { joinClassNames } from "@/components/ui/class-names";
import {
  AlertIcon,
  CameraIcon,
  DropletIcon,
  MicIcon,
} from "@/components/ui/icons";
import { LIST_SKELETON_DELAY_MS } from "@/lib/drop/list-config";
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

// 読み込み中（一度も読めていないとき）。「読み込んでいます…」と、少し待ってから灰色の箱を出す。
// 早く読めたときに箱がちらつかないよう、出すまで待つ（仮。LIST_SKELETON_DELAY_MS）。
// sortMenu は件数の行と同じ位置に置く並び替え（読み込み中は押せない形で渡す）。
export function ListLoading({ sortMenu }: { sortMenu: ReactNode }) {
  return (
    <>
      <ListHeader sortMenu={sortMenu}>
        <span role="status">読み込んでいます…</span>
      </ListHeader>
      <motion.div
        initial={{ opacity: 0 }}
        animate={{ opacity: 1 }}
        transition={{ delay: LIST_SKELETON_DELAY_MS / 1000, duration: 0 }}
      >
        <ListSkeleton />
      </motion.div>
    </>
  );
}

// 一覧の上の行。左に件数（または読み込み中）、右に並び替え。
export function ListHeader({
  children,
  sortMenu,
}: {
  children: ReactNode;
  sortMenu: ReactNode;
}) {
  return (
    <div className="flex items-center justify-between gap-2">
      <p className="m-0 text-[13px] font-medium text-ink-sub">{children}</p>
      {sortMenu}
    </div>
  );
}

type MetaProps = {
  // 表示名（D2。ハンドルネーム、なければニックネーム）。いつも先頭に出す。D1 では渡さない（すべて自分のため）。
  name?: string;
  // 残り寿命の文言。
  remaining: string;
  // 3 時間未満で、警告の文字色にするか。
  expiringSoon: boolean;
  // 距離（「約 60m」「25m以内」）。現在地が分からなければ null。
  distance: string | null;
  // 距離を残り寿命より先に出すか（近い順のとき）。先に出すときは強めて出す（並べている基準のため）。
  distanceFirst: boolean;
  // 写真・音声の印。本文がないとき（見出しで分かるとき）は呼ぶ側で false にする。
  hasImage: boolean;
  hasAudio: boolean;
};

// 行の見出しの下の 1 行。寿命が短い順は「残り 9時間・約 60m」、近い順は「約 60m・残り 9時間」。
// 表示名があれば先頭に付ける（「昼寝したい人・残り 9時間・約 60m」）。
export function ListRowMeta({
  name,
  remaining,
  expiringSoon,
  distance,
  distanceFirst,
  hasImage,
  hasAudio,
}: MetaProps) {
  const remainingText = (
    <span className={expiringSoon ? "font-bold text-warning" : undefined}>
      {remaining}
    </span>
  );
  const distanceText =
    distance &&
    (distanceFirst ? (
      <strong className="font-bold text-ink">{distance}</strong>
    ) : (
      <span>{distance}</span>
    ));
  const [first, second] = distanceFirst
    ? [distanceText, remainingText]
    : [remainingText, distanceText];

  return (
    <span className="flex flex-wrap items-center gap-1.5 text-xs text-ink-sub">
      {name && (
        <>
          <span className="max-w-[12em] truncate">{name}</span>
          <span aria-hidden="true">・</span>
        </>
      )}
      {first}
      {first && second && <span aria-hidden="true">・</span>}
      {second}
      {hasImage && (
        <>
          <CameraIcon size={14} />
          <span className="sr-only">写真あり</span>
        </>
      )}
      {hasAudio && (
        <>
          <MicIcon size={14} />
          <span className="sr-only">音声あり</span>
        </>
      )}
    </span>
  );
}

// 行の見出し。本文がなく補った文言（「写真のDrop」など）は、補助の文字色で出す。
export function ListRowTitle({
  id,
  text,
  placeholder,
}: {
  id: string;
  text: string;
  placeholder: boolean;
}) {
  return (
    <span
      id={id}
      className={joinClassNames(
        "truncate text-[15px] leading-normal",
        placeholder ? "text-ink-sub" : "text-ink",
      )}
    >
      {text}
    </span>
  );
}

// 一覧の知らせ（「このDropは空気に溶けました」）。シートより手前、画面の下に出す。
export function ListToast({ message }: { message: string | null }) {
  if (!message) return null;
  return (
    <p
      role="status"
      className="fixed inset-x-4 bottom-[max(24px,env(safe-area-inset-bottom))] z-20 mx-auto m-0 w-fit max-w-sm rounded-xl border border-line bg-white px-4 py-3 text-sm font-bold text-ink shadow-float"
    >
      {message}
    </p>
  );
}
