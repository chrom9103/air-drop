"use client";

import { type ComponentProps, type ReactNode, useId } from "react";
import {
  type ButtonVariant,
  buttonClassName,
  joinClassNames,
} from "./class-names";

type ButtonProps = ComponentProps<"button"> & {
  variant?: ButtonVariant;
  // 押せない理由。ボタンのすぐ下に出し、aria-describedby で結ぶ（visual-design.md 2.6）。
  reason?: ReactNode;
};

// 主ボタン・削除ボタン・副ボタン・文字だけのボタン（visual-design.md 2.5）。
// 幅は呼び出し側で決める（シートやモーダルの中では className="w-full"）。
export function Button({
  variant = "primary",
  reason,
  className,
  type = "button",
  "aria-describedby": describedBy,
  ...props
}: ButtonProps) {
  const reasonId = useId();
  const button = (
    <button
      type={type}
      className={buttonClassName(variant, reason ? undefined : className)}
      aria-describedby={
        joinClassNames(describedBy, reason ? reasonId : null) || undefined
      }
      {...props}
    />
  );
  if (!reason) return button;

  return (
    <div className={joinClassNames("flex flex-col gap-2", className)}>
      {button}
      <p id={reasonId} className="m-0 text-center text-xs text-ink-sub">
        {reason}
      </p>
    </div>
  );
}
