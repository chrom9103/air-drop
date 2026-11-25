import { joinClassNames } from "@/components/ui/class-names";

type DropCardProps = {
  // 表示名（ハンドルネーム、なければ投稿時のニックネーム）。
  displayName: string;
  // 残り寿命の表示（例：「残り 24時間」）。
  remaining: string;
  bodyText: string | null;
  className?: string;
};

// Drop の中身のカード（デザインキャンバス「C1 プレビュー」）。
// C1 のプレビュー（P2）で、拾った人に見える形として使う。B4（FE-09）でも使う想定。
// 写真・音声（FE-12・FE-13）は、ここに足す。
export function DropCard({
  displayName,
  remaining,
  bodyText,
  className,
}: DropCardProps) {
  return (
    <article
      aria-label="Dropの中身"
      className={joinClassNames(
        "flex flex-col gap-3 rounded-panel bg-white p-4 shadow-modal",
        className,
      )}
    >
      <div className="flex items-baseline justify-between gap-3">
        <strong className="min-w-0 text-[15px] break-words">
          {displayName}
        </strong>
        <span className="shrink-0 text-xs text-ink-sub">{remaining}</span>
      </div>
      {bodyText !== null && (
        <p className="m-0 text-sm leading-[1.7] break-words whitespace-pre-wrap">
          {bodyText}
        </p>
      )}
    </article>
  );
}
