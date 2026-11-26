import type { ReactNode } from "react";

type MediaButtonProps = {
  onClick: () => void;
  disabled?: boolean;
  children: ReactNode;
};

// 写真・音声の欄の、2 列に並べる副ボタン（デザインキャンバス「C1 入力」）。
export function MediaButton({ onClick, disabled, children }: MediaButtonProps) {
  return (
    <button
      type="button"
      onClick={onClick}
      disabled={disabled}
      className="flex h-11 cursor-pointer items-center justify-center gap-1.5 rounded-full border border-line bg-white text-sm font-medium text-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary disabled:cursor-default disabled:opacity-40"
    >
      {children}
    </button>
  );
}
