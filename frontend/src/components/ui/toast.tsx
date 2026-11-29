import { joinClassNames } from "./class-names";

// しばらくしたら消える知らせ（トースト）。シートより手前、画面の下に出す。
// 出しておく時間は呼び出し側で持つ（useTimedMessage）。message が null なら出さない。
// top：画面の上に出す（B4 の下の O2 ボタンや旗を隠さないように。デザインキャンバス「B4 通報したあと」）。
export function Toast({
  message,
  placement = "bottom",
}: {
  message: string | null;
  placement?: "bottom" | "top";
}) {
  if (!message) return null;
  return (
    <p
      role="status"
      className={joinClassNames(
        "fixed inset-x-4 z-20 mx-auto m-0 w-fit max-w-sm rounded-xl border border-line bg-white px-4 py-3 text-sm font-bold text-ink shadow-float",
        placement === "top"
          ? "top-[max(16px,env(safe-area-inset-top))]"
          : "bottom-[max(24px,env(safe-area-inset-bottom))]",
      )}
    >
      {message}
    </p>
  );
}
