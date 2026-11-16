import type { ComponentProps } from "react";
import { PlusIcon } from "./icons";
import { joinClassNames } from "./class-names";

type FabProps = Omit<ComponentProps<"button">, "children"> & {
  // アイコンだけのボタンなので、名前は必ず付ける。
  "aria-label": string;
};

// 投稿ボタン。直径 64px の円に白い＋（visual-design.md 2.5）。
// 置く位置（右下、端から 16px）は地図の画面で決める。
// 押せないときは、ほかのボタンと同じく不透明度 40% にして影を消す（2.6）。
export function Fab({ className, type = "button", ...props }: FabProps) {
  return (
    <button
      type={type}
      className={joinClassNames(
        "inline-flex size-16 cursor-pointer items-center justify-center rounded-full bg-primary text-white shadow-fab",
        "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary",
        "disabled:cursor-default disabled:opacity-40 disabled:shadow-none",
        className,
      )}
      {...props}
    >
      <PlusIcon />
    </button>
  );
}
