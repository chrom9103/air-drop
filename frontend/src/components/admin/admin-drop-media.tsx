"use client";

import { useEffect, useState } from "react";
import { AudioPlayer } from "@/components/ui/audio-player";
import { CloseIcon } from "@/components/ui/icons";
import { joinClassNames } from "@/components/ui/class-names";
import type { AdminDrop } from "@/lib/api/generated/models";
import { FOCUS_RING } from "./parts";

type Props = {
  drop: AdminDrop;
  // 写真か音声を読み込めなかったときに呼ぶ（署名付き URL の期限切れなら、読み直すと直る）。
  onMediaError: () => void;
};

// 詳細に出す Drop の中身（FA・FAm2・FAm3）。写真は押すと全画面、音声は再生ボタン、本文。
// 署名付き URL が読めなければ一度だけ読み直してもらい、それでも読めなければ文言を出す（B4 と同じ考え方）。
// 中身と署名付き URL は個人情報・秘密情報なので、console に出さない。
export function AdminDropMedia({ drop, onMediaError }: Props) {
  const [failedImage, setFailedImage] = useState<string | null>(null);
  const [retriedImage, setRetriedImage] = useState<string | null>(null);
  const [failedAudio, setFailedAudio] = useState<string | null>(null);
  const [retriedAudio, setRetriedAudio] = useState<string | null>(null);
  const [zoomed, setZoomed] = useState(false);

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
    <div className="flex flex-col gap-3.5">
      {drop.image_url &&
        (failedImage === drop.image_url ? (
          <MediaError>写真を読み込めませんでした</MediaError>
        ) : (
          <button
            type="button"
            onClick={() => setZoomed(true)}
            aria-label="写真を全画面で見る"
            className={joinClassNames(
              "block w-full cursor-zoom-in rounded-xl border-0 bg-placeholder p-0",
              FOCUS_RING,
            )}
          >
            {/* 署名付き URL の画像なので、next/image の最適化は使わない。 */}
            {/* eslint-disable-next-line @next/next/no-img-element */}
            <img
              src={drop.image_url}
              alt="Dropの写真"
              onError={handleImageError}
              className="block max-h-56 w-full rounded-xl object-contain"
            />
          </button>
        ))}
      {drop.audio_url &&
        (failedAudio === drop.audio_url ? (
          <MediaError>音声を読み込めませんでした</MediaError>
        ) : (
          <div className="rounded-xl border border-divider bg-white px-3 py-2.5">
            {/* 長さは一覧の API が返さないので、読み込んだ音声から出す。押されるまで読み込まない。 */}
            <AudioPlayer
              src={drop.audio_url}
              durationMs={null}
              onError={handleAudioError}
              preload="none"
            />
          </div>
        ))}
      {drop.body_text !== null && (
        <p className="m-0 text-[15px] leading-[1.7] break-words whitespace-pre-wrap">
          {drop.body_text}
        </p>
      )}
      {zoomed && drop.image_url && (
        <ImageViewer src={drop.image_url} onClose={() => setZoomed(false)} />
      )}
    </div>
  );
}

// 写真の全画面表示。Esc・閉じるボタン・写真の外を押すと閉じる。
function ImageViewer({ src, onClose }: { src: string; onClose: () => void }) {
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") onClose();
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [onClose]);

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label="Dropの写真"
      onClick={onClose}
      className="fixed inset-0 z-30 flex items-center justify-center bg-ink/90 p-4"
    >
      {/* eslint-disable-next-line @next/next/no-img-element */}
      <img
        src={src}
        alt="Dropの写真"
        className="max-h-full max-w-full object-contain"
      />
      <button
        type="button"
        autoFocus
        onClick={onClose}
        aria-label="閉じる"
        className={joinClassNames(
          "absolute top-[max(8px,env(safe-area-inset-top))] right-2 flex size-11 cursor-pointer items-center justify-center rounded-full border-0 bg-white/90 text-ink",
          FOCUS_RING,
        )}
      >
        <CloseIcon />
      </button>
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
