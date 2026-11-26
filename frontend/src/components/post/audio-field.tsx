"use client";

import {
  type ReactNode,
  useCallback,
  useEffect,
  useRef,
  useState,
  useSyncExternalStore,
} from "react";
import { useAudioPlayback } from "@/components/ui/audio-player";
import {
  CloseIcon,
  MicIcon,
  MicOffIcon,
  PauseIcon,
  PlayIcon,
  StopIcon,
} from "@/components/ui/icons";
import {
  AUDIO_MAX_DURATION_MS,
  type DraftAudio,
  formatSeconds,
  type Recording,
  startRecording,
} from "@/lib/post/audio";
import { RECORDING_TICK_MS } from "@/lib/post/config";
import { postDraft } from "@/lib/post/draft";
import { MediaButton } from "./media-button";

// 録音の状態。音声そのものは下書き（lib/post/draft.ts）に持つ。
// starting：マイクの許可を待っている。stopping：止めて、録れたものをまとめている。
// denied・unsupported：録音できない（警告）。failed：録れなかった・上限（512KB）を超えた（エラー）。
export type RecorderStatus =
  | "idle"
  | "starting"
  | "recording"
  | "stopping"
  | "denied"
  | "unsupported"
  | "failed";

export type AudioRecorder = {
  status: RecorderStatus;
  // 録音を始めてからの長さ（ミリ秒）。
  elapsedMs: number;
  start: () => void;
  stop: () => void;
  remove: () => void;
};

// 録音の途中で、プレビューへ進めない状態か。
export function isRecorderBusy(status: RecorderStatus): boolean {
  return (
    status === "starting" || status === "recording" || status === "stopping"
  );
}

function isRecorderNotice(status: RecorderStatus): boolean {
  return status === "denied" || status === "unsupported" || status === "failed";
}

function getServerGeneration(): number {
  return 0;
}

type ActiveRecording = {
  recording: Recording;
  // 始めたときの下書きの世代と、録音の番号。
  since: number;
  request: number;
};

// 録音して下書きに入れる（lib/post/audio.ts）。15 秒たったら自動で止める（デザインキャンバス「C1 バリデーション一覧」）。
// シートが閉じられたとき・ページが裏に回ったときも止め、録れた分を残す。
// 録音中に下書きが消されたら（投稿の成功、401 でログインへ戻すとき）、録れたものは捨てる（写真と同じ）。
// 録音できない理由（警告・エラー）は、シートを開き直したら消す（設定を変えて、もう一度試せるように）。
export function useAudioRecorder(open: boolean): AudioRecorder {
  const [state, setState] = useState<{
    status: RecorderStatus;
    generation: number;
  }>(() => ({ status: "idle", generation: postDraft.getGeneration() }));
  const [elapsedMs, setElapsedMs] = useState(0);
  const generation = useSyncExternalStore(
    postDraft.subscribe,
    postDraft.getGeneration,
    getServerGeneration,
  );
  const requestRef = useRef(0);
  const activeRef = useRef<ActiveRecording | null>(null);
  const timersRef = useRef<{ tick: number; limit: number } | null>(null);
  const openRef = useRef(open);
  const status = state.generation === generation ? state.status : "idle";

  const [prevOpen, setPrevOpen] = useState(open);
  if (prevOpen !== open) {
    setPrevOpen(open);
    if (open && isRecorderNotice(state.status)) {
      setState({ status: "idle", generation: state.generation });
    }
  }

  const clearTimers = useCallback(() => {
    if (!timersRef.current) return;
    window.clearInterval(timersRef.current.tick);
    window.clearTimeout(timersRef.current.limit);
    timersRef.current = null;
  }, []);

  const cancelActive = useCallback(() => {
    clearTimers();
    activeRef.current?.recording.cancel();
    activeRef.current = null;
  }, [clearTimers]);

  const stop = useCallback(async () => {
    const active = activeRef.current;
    if (!active) return;
    activeRef.current = null;
    clearTimers();
    setState({ status: "stopping", generation: active.since });
    const encoded = await active.recording.stop();
    // 止めている間に外された・録り直された。
    if (active.request !== requestRef.current) return;
    const audio: DraftAudio | null = encoded
      ? { ...encoded, url: URL.createObjectURL(encoded.blob) }
      : null;
    if (!postDraft.updateSince(active.since, { audio })) return;
    setState({ status: audio ? "idle" : "failed", generation: active.since });
  }, [clearTimers]);

  const start = useCallback(async () => {
    if (activeRef.current) return;
    const request = ++requestRef.current;
    const since = postDraft.getGeneration();
    setState({ status: "starting", generation: since });
    const result = await startRecording();
    // 許可を待っている間に、外された・下書きが消された・シートが閉じられた。
    if (
      request !== requestRef.current ||
      since !== postDraft.getGeneration() ||
      !openRef.current
    ) {
      if (result.ok) result.recording.cancel();
      if (request === requestRef.current) {
        setState({ status: "idle", generation: since });
      }
      return;
    }
    if (!result.ok) {
      setState({ status: result.error, generation: since });
      return;
    }
    activeRef.current = { recording: result.recording, since, request };
    // 録り直すときは、前の音声を外す。
    postDraft.update({ audio: null });
    setElapsedMs(0);
    const startedAt = performance.now();
    const tick = window.setInterval(() => {
      setElapsedMs(
        Math.min(AUDIO_MAX_DURATION_MS, performance.now() - startedAt),
      );
    }, RECORDING_TICK_MS);
    const limit = window.setTimeout(() => void stop(), AUDIO_MAX_DURATION_MS);
    timersRef.current = { tick, limit };
    setState({ status: "recording", generation: since });
  }, [stop]);

  const remove = useCallback(() => {
    requestRef.current++;
    cancelActive();
    postDraft.update({ audio: null });
    setState({ status: "idle", generation: postDraft.getGeneration() });
  }, [cancelActive]);

  // 録音中に下書きが消されたら、録れたものを捨てる。
  useEffect(() => {
    const active = activeRef.current;
    if (active && active.since !== generation) {
      requestRef.current++;
      cancelActive();
    }
  }, [generation, cancelActive]);

  // シートが閉じられたら止めて、録れた分を残す。
  useEffect(() => {
    openRef.current = open;
    if (!open) void stop();
  }, [open, stop]);

  // ページが裏に回ったら止めて、録れた分を残す。
  useEffect(() => {
    function handleVisibility() {
      if (document.visibilityState === "hidden") void stop();
    }
    document.addEventListener("visibilitychange", handleVisibility);
    return () =>
      document.removeEventListener("visibilitychange", handleVisibility);
  }, [stop]);

  // 画面から外れたら、録音をやめてマイクを解放する。
  useEffect(() => cancelActive, [cancelActive]);

  return {
    status,
    elapsedMs,
    start: () => void start(),
    stop: () => void stop(),
    remove,
  };
}

// 録音中の表示か、録音した音声（再生と外すボタン付き）。どちらでもなければ何も出さない。
// デザインキャンバス「C1 入力」の音声の枠（高さ 64px）。
export function AudioPreview({
  audio,
  recorder,
}: {
  audio: DraftAudio | null;
  recorder: AudioRecorder;
}) {
  if (recorder.status === "recording" || recorder.status === "stopping") {
    return (
      <AudioFrame>
        <span className="flex size-11 items-center justify-center">
          <span
            aria-hidden="true"
            className="size-3 rounded-full bg-error motion-safe:animate-pulse"
          />
        </span>
        <span className="pr-1 text-sm font-bold tabular-nums">
          <span className="sr-only">録音中 </span>
          {formatSeconds(recorder.elapsedMs / 1000)} /{" "}
          {formatSeconds(AUDIO_MAX_DURATION_MS / 1000)}
        </span>
      </AudioFrame>
    );
  }
  if (!audio) return null;
  return <RecordedAudio audio={audio} onRemove={recorder.remove} />;
}

function RecordedAudio({
  audio,
  onRemove,
}: {
  audio: DraftAudio;
  onRemove: () => void;
}) {
  const playback = useAudioPlayback(audio.url);
  const total = formatSeconds(Math.round(audio.durationMs / 1000));
  return (
    <AudioFrame>
      <button
        type="button"
        onClick={playback.toggle}
        aria-label={
          playback.playing ? "再生を一時停止" : `録音を再生（${total}）`
        }
        className="flex size-11 cursor-pointer items-center justify-center rounded-full border-0 bg-primary p-0 text-white focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
      >
        {playback.playing ? <PauseIcon size={14} /> : <PlayIcon size={14} />}
      </button>
      <span className="text-sm font-bold tabular-nums">
        {playback.playing || playback.position > 0
          ? formatSeconds(playback.position)
          : total}
      </span>
      <button
        type="button"
        aria-label="音声を外す"
        onClick={() => {
          playback.pause();
          onRemove();
        }}
        className="flex h-11 w-8 cursor-pointer items-center justify-center border-0 bg-transparent p-0 text-ink-sub focus-visible:outline-2 focus-visible:outline-primary"
      >
        <CloseIcon size={16} />
      </button>
      <audio {...playback.audioProps} preload="metadata" />
    </AudioFrame>
  );
}

function AudioFrame({ children }: { children: ReactNode }) {
  return (
    <div className="flex h-16 items-center gap-2 rounded-[10px] border border-line pr-3 pl-2.5">
      {children}
    </div>
  );
}

// 録音できないとき（警告）・録れなかったとき（エラー）。デザインキャンバス「入力：写真・音声・位置の問題」。
export function AudioNotice({ recorder }: { recorder: AudioRecorder }) {
  const { status } = recorder;
  if (status === "failed") {
    return (
      <div className="grid grid-cols-[64px_minmax(0,1fr)] items-center gap-3">
        <div className="flex size-16 items-center justify-center rounded-[10px] border-2 border-error bg-error-bg text-error">
          <MicOffIcon size={22} />
        </div>
        <div className="flex min-w-0 flex-col gap-0.5">
          <p role="alert" className="m-0 text-[13px] font-bold text-error">
            録音できませんでした
          </p>
          <button
            type="button"
            onClick={recorder.start}
            className="h-8 cursor-pointer self-start border-0 bg-transparent p-0 text-[13px] font-bold text-primary underline focus-visible:outline-2 focus-visible:outline-primary"
          >
            もう一度録音する
          </button>
        </div>
      </div>
    );
  }
  if (status !== "denied" && status !== "unsupported") return null;
  return (
    <div className="grid grid-cols-[64px_minmax(0,1fr)] items-center gap-3">
      <div className="flex size-16 items-center justify-center rounded-[10px] bg-warning-bg text-warning">
        <MicOffIcon size={22} />
      </div>
      <p role="alert" className="m-0 text-[13px] leading-[1.6] text-warning">
        {status === "denied"
          ? "マイクが許可されていないため、録音できません。ブラウザの設定から許可してください"
          : "このブラウザでは録音できません"}
      </p>
    </div>
  );
}

// 録音する・止める・録り直すボタン。録音できないとき（AudioNotice を出すとき）は出さない。
export function AudioButton({
  hasAudio,
  recorder,
}: {
  hasAudio: boolean;
  recorder: AudioRecorder;
}) {
  const { status } = recorder;
  if (isRecorderNotice(status)) return null;
  if (status === "recording" || status === "stopping") {
    return (
      <MediaButton onClick={recorder.stop} disabled={status === "stopping"}>
        <StopIcon size={16} className="text-error" />
        止める
      </MediaButton>
    );
  }
  return (
    <MediaButton onClick={recorder.start} disabled={status === "starting"}>
      <MicIcon size={18} />
      {hasAudio ? "録り直す" : "録音する（15秒）"}
    </MediaButton>
  );
}
