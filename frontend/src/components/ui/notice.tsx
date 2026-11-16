import type { ReactNode } from "react";
import { ErrorIcon, WarningIcon } from "./icons";
import { joinClassNames } from "./class-names";

type NoticeProps = {
  // warning：利用者の状況のために操作できないとき。error：操作が失敗したとき（visual-design.md 2.1）。
  kind: "warning" | "error";
  title: ReactNode;
  children?: ReactNode;
  className?: string;
};

// 状態の表示。色だけでは見分けられない人もいるので、アイコンと文言を必ず添える。
export function Notice({ kind, title, children, className }: NoticeProps) {
  const Icon = kind === "warning" ? WarningIcon : ErrorIcon;
  return (
    <div
      role={kind === "error" ? "alert" : "status"}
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
      </div>
    </div>
  );
}
