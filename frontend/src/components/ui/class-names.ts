// 部品の見た目のクラスを組み立てる。React に依存しないので、node のテストで確かめる。
// 値は DEC-04（docs/design/visual-design.md 2.5・2.6）。

export type ButtonVariant =
  "primary" | "primary-small" | "danger" | "secondary" | "text";

// 押せないときは、押せるときの見た目のまま全体を不透明度 40% にして影を消す（2.6）。
const BASE =
  "inline-flex items-center justify-center gap-2 cursor-pointer select-none " +
  "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary " +
  "disabled:cursor-default disabled:opacity-40 disabled:shadow-none";

const VARIANTS: Record<ButtonVariant, string> = {
  primary:
    "h-12 rounded-button bg-primary px-6 text-[15px] font-bold text-white",
  // 一覧の行の中の主ボタン（O2を送る）。高さ 36px（デザインキャンバス「D1 自分のDrop」）。
  // 行の余白を含めて押せる範囲を確保する（帯の中の操作と同じ考え方。ui/notice.tsx）。
  "primary-small":
    "h-9 rounded-full bg-primary px-3.5 text-[13px] font-bold text-white",
  danger: "h-12 rounded-button bg-error px-6 text-[15px] font-bold text-white",
  secondary:
    "h-12 rounded-button border border-line bg-white px-6 text-[15px] font-bold text-ink",
  text: "h-11 bg-transparent px-4 text-[13px] text-ink-sub",
};

export function buttonClassName(
  variant: ButtonVariant,
  className?: string,
): string {
  return joinClassNames(BASE, VARIANTS[variant], className);
}

export function joinClassNames(
  ...names: (string | false | null | undefined)[]
): string {
  return names.filter(Boolean).join(" ");
}
