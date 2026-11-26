// 部品で使うアイコン。飾りなので読み上げない（意味は文言やボタンの aria-label で伝える）。

import type { ReactNode } from "react";

type IconProps = { size?: number; className?: string };

function Svg({
  size = 20,
  strokeWidth = 2,
  className,
  children,
}: IconProps & { strokeWidth?: number; children: ReactNode }) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      aria-hidden="true"
      fill="none"
      stroke="currentColor"
      strokeWidth={strokeWidth}
      strokeLinecap="round"
      strokeLinejoin="round"
      className={className}
    >
      {children}
    </svg>
  );
}

export function CloseIcon(props: IconProps) {
  return (
    <Svg {...props}>
      <path d="M6 6l12 12M18 6L6 18" />
    </Svg>
  );
}

export function PlusIcon(props: IconProps) {
  return (
    <Svg size={26} strokeWidth={2.4} {...props}>
      <path d="M12 5v14M5 12h14" />
    </Svg>
  );
}

export function WarningIcon(props: IconProps) {
  return (
    <Svg {...props}>
      <path d="M12 3 2 20h20L12 3z" />
      <path d="M12 10v4M12 17h.01" />
    </Svg>
  );
}

export function ErrorIcon(props: IconProps) {
  return (
    <Svg {...props}>
      <circle cx="12" cy="12" r="9" />
      <path d="M9 9l6 6M15 9l-6 6" />
    </Svg>
  );
}

// オフライン（電波に斜線。デザインキャンバス「E オフライン」）。
export function OfflineIcon(props: IconProps) {
  return (
    <Svg {...props}>
      <path d="M2 8.5a15 15 0 0 1 20 0M5.5 12a10 10 0 0 1 13 0M9 15.5a5 5 0 0 1 6 0M12 19h.01M3 3l18 18" />
    </Svg>
  );
}

// 現在地へ移るボタン（照準の形）。
export function LocateIcon(props: IconProps) {
  return (
    <Svg {...props}>
      <circle cx="12" cy="12" r="7" />
      <circle cx="12" cy="12" r="2" fill="currentColor" />
      <path d="M12 2v3M12 19v3M2 12h3M19 12h3" />
    </Svg>
  );
}

// 写真を撮る・選ぶボタン（カメラの形）。
export function CameraIcon(props: IconProps) {
  return (
    <Svg strokeWidth={1.8} {...props}>
      <path d="M4 8h3l2-3h6l2 3h3v11H4z" />
      <circle cx="12" cy="13" r="3.5" />
    </Svg>
  );
}

// 写真を読み込めなかったとき（カメラに ×）。
export function CameraErrorIcon(props: IconProps) {
  return (
    <Svg strokeWidth={1.8} {...props}>
      <path d="M4 8h3l2-3h6l2 3h3v11H4z" />
      <path d="M9 10l6 6M15 10l-6 6" />
    </Svg>
  );
}

// 削除する（ごみ箱の形。デザインキャンバス「D1 自分のDrop」）。
export function TrashIcon(props: IconProps) {
  return (
    <Svg strokeWidth={1.8} {...props}>
      <path d="M4 7h16M10 11v6M14 11v6M6 7l1 13h10l1-13M9 7V4h6v3" />
    </Svg>
  );
}

// 音声がある（マイクの形）。
export function MicIcon(props: IconProps) {
  return (
    <Svg {...props}>
      <rect x="9" y="3" width="6" height="11" rx="3" />
      <path d="M5 11a7 7 0 0 0 14 0M12 18v3" />
    </Svg>
  );
}

// エラーの文の頭に付ける小さな印（丸に !。デザインキャンバス「行の状態（正常系以外）」）。
export function AlertIcon(props: IconProps) {
  return (
    <Svg strokeWidth={2.2} {...props}>
      <circle cx="12" cy="12" r="9" />
      <path d="M12 7v6M12 16.5h.01" />
    </Svg>
  );
}

// しずく（一覧が空のときの絵）。
export function DropletIcon({ size = 40, className }: IconProps) {
  return (
    <svg
      width={size}
      height={size * 1.2}
      viewBox="0 0 120 120"
      aria-hidden="true"
      fill="none"
      stroke="currentColor"
      strokeWidth={8}
      strokeLinejoin="round"
      className={className}
    >
      <path d="M60 10 C60 10 30 46 30 68 A30 30 0 0 0 90 68 C90 46 60 10 60 10 Z" />
    </svg>
  );
}

// 並び替え（長さの違う 3 本線。デザインキャンバス「D1 自分のDrop」）。
export function SortIcon(props: IconProps) {
  return (
    <Svg {...props}>
      <path d="M4 6h16M4 12h10M4 18h5" />
    </Svg>
  );
}

// 選んでいる項目の印。
export function CheckIcon(props: IconProps) {
  return (
    <Svg strokeWidth={2.4} {...props}>
      <path d="M5 12l5 5 9-10" />
    </Svg>
  );
}
