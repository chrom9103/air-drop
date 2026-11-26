import { AudioPlayer } from "@/components/ui/audio-player";
import { joinClassNames } from "@/components/ui/class-names";

type DropCardProps = {
  // 表示名（ハンドルネーム、なければ投稿時のニックネーム）。
  displayName: string;
  // 残り寿命の表示（例：「残り 24時間」）。
  remaining: string;
  bodyText: string | null;
  // 写真の URL（P2 では縮めた写真の object URL）。なければ null。
  imageUrl: string | null;
  // 音声の URL（P2 では録音した音声の object URL）と長さ（ミリ秒）。なければ null。
  audio: { url: string; durationMs: number } | null;
  className?: string;
};

// Drop の中身のカード（デザインキャンバス「C1 プレビュー」）。
// C1 のプレビュー（P2）で、拾った人に見える形として使う。B4（FE-09）でも使う想定。
// 写真は表示名の下・本文の上に、高さ 128px で出す。音声は本文の下に、プレーヤーで出す（デザインキャンバス「C1 プレビュー」）。
export function DropCard({
  displayName,
  remaining,
  bodyText,
  imageUrl,
  audio,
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
      {imageUrl && (
        // object URL や署名付き URL の画像なので、next/image の最適化は使わない。
        // eslint-disable-next-line @next/next/no-img-element
        <img
          src={imageUrl}
          alt="Dropの写真"
          className="h-32 w-full rounded-xl bg-placeholder object-cover"
        />
      )}
      {bodyText !== null && (
        <p className="m-0 text-sm leading-[1.7] break-words whitespace-pre-wrap">
          {bodyText}
        </p>
      )}
      {audio && <AudioPlayer src={audio.url} durationMs={audio.durationMs} />}
    </article>
  );
}
