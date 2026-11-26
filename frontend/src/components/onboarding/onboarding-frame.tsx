import type { ReactNode } from "react";

// 初回の画面（A1〜A4）と、ガイドラインのページ（/guidelines）の共通の枠。
// 上は「AirDrop」の名前、中身は上から左そろえ、操作はいつも画面の下に固定する。
// 真ん中に寄せると、文が短い画面で空きが大きくなり、ボタンの位置も画面ごとに変わるため。
export function OnboardingFrame({
  children,
  footer,
}: {
  children: ReactNode;
  footer?: ReactNode;
}) {
  return (
    <section className="flex min-h-dvh w-full flex-col bg-white">
      <header className="px-6 pt-6">
        <p className="m-0 text-sm font-bold tracking-wide text-primary">
          AirDrop
        </p>
      </header>
      <div className="flex flex-1 flex-col">{children}</div>
      {footer && (
        <footer className="px-6 pt-4 pb-[max(24px,env(safe-area-inset-bottom))]">
          {footer}
        </footer>
      )}
    </section>
  );
}

// 枠の中の本文。見出し・説明・入力などを、左そろえで縦に並べる。
export function OnboardingBody({
  title,
  lead,
  children,
}: {
  title: string;
  lead?: ReactNode;
  children?: ReactNode;
}) {
  return (
    <div className="flex flex-col gap-6 px-6 pt-10">
      <div className="flex flex-col gap-3">
        <h1 className="m-0 text-2xl font-bold leading-tight tracking-tight text-ink">
          {title}
        </h1>
        {lead && (
          <p className="m-0 text-[15px] leading-7 text-ink-sub">{lead}</p>
        )}
      </div>
      {children}
    </div>
  );
}
