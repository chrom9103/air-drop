import type { ComponentType, CSSProperties, ReactNode } from "react";
import { ErrorIcon, WarningIcon } from "./icons";
import { joinClassNames } from "./class-names";

type NoticeProps = {
  // warning：利用者の状況のために操作できないとき。error：操作が失敗したとき（visual-design.md 2.1）。
  kind: "warning" | "error";
  title: ReactNode;
  children?: ReactNode;
  // 既定のアイコン（警告は三角、エラーは丸に ×）の代わりに使うアイコン。
  icon?: ComponentType<{ className?: string }>;
  // 文の下に置く操作（「キャンパスを表示」など。NoticeAction を使う）。
  action?: ReactNode;
  className?: string;
  // 位置など、クラスで書けない値（安全領域を使った上端の位置など）。
  style?: CSSProperties;
};

// 状態の表示。色だけでは見分けられない人もいるので、アイコンと文言を必ず添える。
export function Notice({
  kind,
  title,
  children,
  icon,
  action,
  className,
  style,
}: NoticeProps) {
  const Icon = icon ?? (kind === "warning" ? WarningIcon : ErrorIcon);
  return (
    <div
      role={kind === "error" ? "alert" : "status"}
      style={style}
      className={joinClassNames(
        "flex items-start gap-2.5 rounded-xl px-3.5 py-3",
        kind === "warning"
          ? "bg-warning-bg text-warning"
          : "bg-error-bg text-error",
        className,
      )}
    >
      <Icon className="mt-px shrink-0" />
      <div className="flex min-w-0 flex-col gap-0.5">
        <strong className="text-sm font-bold">{title}</strong>
        {children && <span className="text-[13px]">{children}</span>}
        {action}
      </div>
    </div>
  );
}

type NoticeActionProps = {
  onClick: () => void;
  children: ReactNode;
};

// 帯の中の操作（デザインキャンバス「E キャンパスの外」）。帯の文字色のまま、下線を付けた文字のボタンにする。
// 高さは 36px（帯の中なので 44px より低いが、帯の余白を含めて押せる範囲を確保する）。
export function NoticeAction({ onClick, children }: NoticeActionProps) {
  return (
    <button
      type="button"
      onClick={onClick}
      className="h-9 cursor-pointer self-start border-0 bg-transparent p-0 text-[13px] font-bold text-current underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-current"
    >
      {children}
    </button>
  );
}
