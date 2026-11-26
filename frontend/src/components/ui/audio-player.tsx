"use client";

import {
  type AudioHTMLAttributes,
  type RefObject,
  useCallback,
  useRef,
  useState,
} from "react";
import { PauseIcon, PlayIcon } from "@/components/ui/icons";
import { formatSeconds } from "@/lib/post/audio";

export type AudioPlayback = {
  playing: boolean;
  // 再生している位置（秒）。
  position: number;
  toggle: () => void;
  pause: () => void;
  // 見えない <audio> に渡す。
  audioProps: AudioHTMLAttributes<HTMLAudioElement> & {
    ref: RefObject<HTMLAudioElement | null>;
  };
};

// 1 つの音声を再生・一時停止する。src が変わったら、止まった状態から数え直す。
// 再生できなかったとき（自動再生の制限など）は止まった状態に戻す。読み込めなければ onError を呼ぶ。
export function useAudioPlayback(
  src: string,
  onError?: () => void,
): AudioPlayback {
  const ref = useRef<HTMLAudioElement>(null);
  const [playing, setPlaying] = useState(false);
  const [position, setPosition] = useState(0);
  const [currentSrc, setCurrentSrc] = useState(src);
  if (currentSrc !== src) {
    setCurrentSrc(src);
    setPlaying(false);
    setPosition(0);
  }

  const toggle = useCallback(() => {
    const el = ref.current;
    if (!el) return;
    if (el.paused) {
      el.play().catch(() => setPlaying(false));
    } else {
      el.pause();
    }
  }, []);

  const pause = useCallback(() => {
    ref.current?.pause();
  }, []);

  return {
    playing,
    position,
    toggle,
    pause,
    audioProps: {
      ref,
      src,
      onPlay: () => setPlaying(true),
      onPause: () => setPlaying(false),
      onTimeUpdate: (e) => setPosition(e.currentTarget.currentTime),
      onEnded: (e) => {
        setPlaying(false);
        setPosition(0);
        e.currentTarget.currentTime = 0;
      },
      onError,
    },
  };
}

type AudioPlayerProps = {
  src: string;
  // 録音した長さ（ミリ秒。audio_duration_ms）。分からなければ null で、読み込めた長さを使う。
  // Chrome で録音した WebM は、<audio> の duration が Infinity になることがあるため、こちらを優先する。
  durationMs: number | null;
  // 読み込めなかったときに呼ぶ（署名付き URL の期限切れなど）。
  onError?: () => void;
  // 署名付き URL は、押されるまで読み込まない。
  preload?: "none" | "metadata";
};

// 音声のプレーヤー（デザインキャンバス「C1 プレビュー」）。再生ボタン、進み具合のバー、長さを横に並べる。
// 止まっている間は全体の長さを、再生している間は再生した位置を出す。
// P2 のカード（components/drop/drop-card.tsx）と B4 の中身（components/drop/drop-content.tsx）で使う。
// 署名付き URL は個人情報なので、console に出さない。
export function AudioPlayer({
  src,
  durationMs,
  onError,
  preload = "metadata",
}: AudioPlayerProps) {
  const playback = useAudioPlayback(src, onError);
  const [loadedDuration, setLoadedDuration] = useState<number | null>(null);
  const duration =
    durationMs !== null ? durationMs / 1000 : (loadedDuration ?? 0);
  const progress = duration > 0 ? Math.min(1, playback.position / duration) : 0;
  const showPosition = playback.playing || playback.position > 0;
  const total = formatSeconds(Math.round(duration));

  return (
    <div className="flex items-center gap-2.5">
      <button
        type="button"
        onClick={playback.toggle}
        aria-label={
          playback.playing
            ? "音声を一時停止"
            : duration > 0
              ? `音声を再生（${total}）`
              : "音声を再生"
        }
        className="flex size-11 flex-none cursor-pointer items-center justify-center rounded-full border-0 bg-primary p-0 text-white focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
      >
        {playback.playing ? <PauseIcon size={14} /> : <PlayIcon size={14} />}
      </button>
      <div
        aria-hidden="true"
        className="h-1 flex-1 overflow-hidden rounded-sm bg-divider"
      >
        <div
          className="h-full bg-primary"
          style={{ width: `${progress * 100}%` }}
        />
      </div>
      <span className="text-xs text-ink-sub tabular-nums">
        {showPosition ? formatSeconds(playback.position) : total}
      </span>
      <audio
        {...playback.audioProps}
        preload={preload}
        onLoadedMetadata={(e) => {
          const d = e.currentTarget.duration;
          if (Number.isFinite(d)) setLoadedDuration(d);
        }}
      />
    </div>
  );
}
