import type { ComponentProps } from "react";
import { CloseIcon } from "./icons";
import { joinClassNames } from "./class-names";

// 閉じるボタン。背景なしの × で、押せる範囲は 44×44px（visual-design.md 2.5）。
export function CloseButton({
  className,
  "aria-label": label = "閉じる",
  type = "button",
  ...props
}: ComponentProps<"button">) {
  return (
    <button
      type={type}
      aria-label={label}
      className={joinClassNames(
        "inline-flex size-11 shrink-0 cursor-pointer items-center justify-center bg-transparent text-ink",
        "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary",
        className,
      )}
      {...props}
    >
      <CloseIcon />
    </button>
  );
}
