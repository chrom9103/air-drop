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

// 録音するボタン・音声がある印（マイクの形）。
export function MicIcon(props: IconProps) {
  return (
    <Svg strokeWidth={1.8} {...props}>
      <rect x="9" y="3" width="6" height="11" rx="3" />
      <path d="M5 11a7 7 0 0 0 14 0M12 18v3" />
    </Svg>
  );
}

// 録音できないとき（マイクに斜線。デザインキャンバス「入力：写真・音声・位置の問題」）。
export function MicOffIcon(props: IconProps) {
  return (
    <Svg strokeWidth={1.8} {...props}>
      <rect x="9" y="3" width="6" height="11" rx="3" />
      <path d="M5 11a7 7 0 0 0 14 0M12 18v3M4 4l16 16" />
    </Svg>
  );
}

// 録音を止めるボタン（四角）。
export function StopIcon(props: IconProps) {
  return (
    <Svg strokeWidth={0} {...props}>
      <rect x="6" y="6" width="12" height="12" rx="2" fill="currentColor" />
    </Svg>
  );
}

// 再生するボタン（三角。塗り）。
export function PlayIcon(props: IconProps) {
  return (
    <Svg strokeWidth={0} {...props}>
      <path d="M8 5v14l11-7z" fill="currentColor" />
    </Svg>
  );
}

// 再生を止めるボタン（2 本の縦棒。塗り）。
export function PauseIcon(props: IconProps) {
  return (
    <Svg strokeWidth={0} {...props}>
      <path d="M7 5h3.5v14H7zM13.5 5H17v14h-3.5z" fill="currentColor" />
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

// 地図で見る（地図のピンの形。デザインキャンバス「D2 拾ったDrop」）。
export function MapPinIcon(props: IconProps) {
  return (
    <Svg size={22} strokeWidth={1.8} {...props}>
      <path d="M12 21s7-6.2 7-12a7 7 0 0 0-14 0c0 5.8 7 12 7 12z" />
      <circle cx="12" cy="9" r="2.5" />
    </Svg>
  );
}

// 設定（歯車の形。地図の上部の導線）。
export function SettingsIcon(props: IconProps) {
  return (
    <Svg strokeWidth={1.8} {...props}>
      <path d="M12.22 2h-.44a2 2 0 0 0-2 2v.18a2 2 0 0 1-1 1.73l-.43.25a2 2 0 0 1-2 0l-.15-.08a2 2 0 0 0-2.73.73l-.22.38a2 2 0 0 0 .73 2.73l.15.1a2 2 0 0 1 1 1.72v.51a2 2 0 0 1-1 1.74l-.15.09a2 2 0 0 0-.73 2.73l.22.38a2 2 0 0 0 2.73.73l.15-.08a2 2 0 0 1 2 0l.43.25a2 2 0 0 1 1 1.73V20a2 2 0 0 0 2 2h.44a2 2 0 0 0 2-2v-.18a2 2 0 0 1 1-1.73l.43-.25a2 2 0 0 1 2 0l.15.08a2 2 0 0 0 2.73-.73l.22-.39a2 2 0 0 0-.73-2.73l-.15-.08a2 2 0 0 1-1-1.74v-.5a2 2 0 0 1 1-1.74l.15-.09a2 2 0 0 0 .73-2.73l-.22-.38a2 2 0 0 0-2.73-.73l-.15.08a2 2 0 0 1-2 0l-.43-.25a2 2 0 0 1-1-1.73V4a2 2 0 0 0-2-2z" />
      <circle cx="12" cy="12" r="3" />
    </Svg>
  );
}

// 書き換える（えんぴつの形。デザインキャンバス「D3 設定」）。
export function PencilIcon(props: IconProps) {
  return (
    <Svg size={16} {...props}>
      <path d="M4 20h4L19 9l-4-4L4 16v4z" />
    </Svg>
  );
}

// 文書（ガイドライン。デザインキャンバス「D3 設定」）。
export function DocumentIcon(props: IconProps) {
  return (
    <Svg strokeWidth={1.8} {...props}>
      <path d="M6 3h9l4 4v14H6z" />
      <path d="M9 11h7M9 15h7" />
    </Svg>
  );
}

// ログアウト（デザインキャンバス「D3 設定」）。
export function LogoutIcon(props: IconProps) {
  return (
    <Svg strokeWidth={1.8} {...props}>
      <path d="M14 4h5v16h-5M10 8l-4 4 4 4M6 12h10" />
    </Svg>
  );
}

// 別の画面へ移る行の右端の印。
export function ChevronRightIcon(props: IconProps) {
  return (
    <Svg size={16} {...props}>
      <path d="M9 5l7 7-7 7" />
    </Svg>
  );
}

// 前の画面に戻る（管理画面の詳細から一覧へ。デザインキャンバス「F1 案A スマホ：詳細」）。
export function ChevronLeftIcon(props: IconProps) {
  return (
    <Svg {...props}>
      <path d="M15 5l-7 7 7 7" />
    </Svg>
  );
}

// 管理画面（盾の形。デザインキャンバス「D3 設定（運営のとき）」）。
export function ShieldIcon(props: IconProps) {
  return (
    <Svg strokeWidth={1.8} {...props}>
      <path d="M12 3l7 3v5c0 4.5-3 8-7 10-4-2-7-5.5-7-10V6z" />
      <path d="M9 12l2 2 4-4" />
    </Svg>
  );
}

// アプリの地図に戻る（折った地図の形。デザインキャンバス「F1 案A スマホ：一覧」）。
export function MapIcon(props: IconProps) {
  return (
    <Svg size={22} strokeWidth={1.8} {...props}>
      <path d="M3 6.5l6-2.5 6 2.5 6-2.5v13.5l-6 2.5-6-2.5-6 2.5z" />
      <path d="M9 4v13.5M15 6.5V20" />
    </Svg>
  );
}

// Discord のロゴ（D3 で、Discord でログインしていることを示す）。塗りの形なので Svg を使わない。
export function DiscordIcon({ size = 16, className }: IconProps) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      aria-hidden="true"
      fill="currentColor"
      className={className}
    >
      <path d="M20.317 4.3698a19.7913 19.7913 0 00-4.8851-1.5152.0741.0741 0 00-.0785.0371c-.211.3753-.4447.8648-.6083 1.2495-1.8447-.2762-3.68-.2762-5.4868 0-.1636-.3933-.4058-.8742-.6177-1.2495a.077.077 0 00-.0785-.037 19.7363 19.7363 0 00-4.8852 1.515.0699.0699 0 00-.0321.0277C.5334 9.0458-.319 13.5799.0992 18.0578a.0824.0824 0 00.0312.0561c2.0528 1.5076 4.0413 2.4228 5.9929 3.0294a.0777.0777 0 00.0842-.0276c.4616-.6304.8731-1.2952 1.226-1.9942a.076.076 0 00-.0416-.1057c-.6528-.2476-1.2743-.5495-1.8722-.8923a.077.077 0 01-.0076-.1277c.1258-.0943.2517-.1923.3718-.2914a.0743.0743 0 01.0776-.0105c3.9278 1.7933 8.18 1.7933 12.0614 0a.0739.0739 0 01.0785.0095c.1202.099.246.1981.3728.2924a.077.077 0 01-.0066.1276 12.2986 12.2986 0 01-1.873.8914.0766.0766 0 00-.0407.1067c.3604.698.7719 1.3628 1.225 1.9932a.076.076 0 00.0842.0286c1.961-.6067 3.9495-1.5219 6.0023-3.0294a.077.077 0 00.0313-.0552c.5004-5.177-.8382-9.6739-3.5485-13.6604a.061.061 0 00-.0312-.0286zM8.02 15.3312c-1.1825 0-2.1569-1.0857-2.1569-2.419 0-1.3332.9555-2.4189 2.157-2.4189 1.2108 0 2.1757 1.0952 2.1568 2.419 0 1.3332-.9555 2.4189-2.1569 2.4189zm7.9748 0c-1.1825 0-2.1569-1.0857-2.1569-2.419 0-1.3332.9554-2.4189 2.1569-2.4189 1.2108 0 2.1757 1.0952 2.1568 2.419 0 1.3332-.946 2.4189-2.1568 2.4189z" />
    </svg>
  );
}

// 通報する（旗の形。デザインキャンバス「B4 O2 と通報の旗を 1 行に」）。filled なら塗りの旗（通報済み）。
export function FlagIcon({
  filled,
  ...props
}: IconProps & { filled?: boolean }) {
  return (
    <Svg {...props}>
      <path d="M5 21V4" />
      <path d="M5 4h11l-2 4 2 4H5" fill={filled ? "currentColor" : "none"} />
    </Svg>
  );
}
