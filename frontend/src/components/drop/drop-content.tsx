"use client";

import { useState } from "react";
import { AudioPlayer } from "@/components/ui/audio-player";
import type { DropView } from "@/lib/drop/api";

type Props = {
  drop: DropView;
  // 写真か音声を読み込めなかったときに呼ぶ（署名付き URL の期限切れなら、読み直すと直る）。
  onMediaError: () => void;
};

// B4 の中身（デザインキャンバス「シート（B4 の例）」）。写真・本文・音声。
// 表示名と残り寿命はシートの見出しに出す。O2 ボタン（FE-10）はシート（drop-sheet.tsx）で下に置く。通報ボタン（FE-19）はそのタスクで足す。
// 署名付き URL の期限が切れて読めなかったら、一度だけ読み直してもらう。それでも読めなければ、文言を出す。
// 中身と署名付き URL は個人情報なので、console に出さない。
export function DropContent({ drop, onMediaError }: Props) {
  // 読み直したあとの URL でも失敗したか。URL が変わったら数え直す。
  const [failedImage, setFailedImage] = useState<string | null>(null);
  const [retriedImage, setRetriedImage] = useState<string | null>(null);
  const [failedAudio, setFailedAudio] = useState<string | null>(null);
  const [retriedAudio, setRetriedAudio] = useState<string | null>(null);

  function handleImageError() {
    if (!drop.image_url) return;
    if (retriedImage === null) {
      setRetriedImage(drop.image_url);
      onMediaError();
    } else {
      setFailedImage(drop.image_url);
    }
  }

  function handleAudioError() {
    if (!drop.audio_url) return;
    if (retriedAudio === null) {
      setRetriedAudio(drop.audio_url);
      onMediaError();
    } else {
      setFailedAudio(drop.audio_url);
    }
  }

  return (
    <div className="flex flex-col gap-4">
      {drop.image_url &&
        (failedImage === drop.image_url ? (
          <MediaError>写真を読み込めませんでした</MediaError>
        ) : (
          // 署名付き URL の画像なので、next/image の最適化は使わない。
          // eslint-disable-next-line @next/next/no-img-element
          <img
            src={drop.image_url}
            alt="Dropの写真"
            onError={handleImageError}
            className="max-h-60 w-full rounded-xl bg-placeholder object-contain"
          />
        ))}
      {drop.body_text !== null && (
        <p className="m-0 text-[15px] leading-[1.7] break-words whitespace-pre-wrap">
          {drop.body_text}
        </p>
      )}
      {drop.audio_url &&
        (failedAudio === drop.audio_url ? (
          <MediaError>音声を読み込めませんでした</MediaError>
        ) : (
          // 署名付き URL なので、押されるまで読み込まない。
          <AudioPlayer
            src={drop.audio_url}
            durationMs={drop.audio_duration_ms}
            onError={handleAudioError}
            preload="none"
          />
        ))}
    </div>
  );
}

function MediaError({ children }: { children: string }) {
  return (
    <p className="m-0 rounded-xl bg-placeholder px-4 py-6 text-center text-[13px] text-ink-sub">
      {children}
    </p>
  );
}
