// 投稿（C1）に添える音声の録音（FE-13、docs/pages/post.md）。
// WebM（Opus）で録音できればそれを使い、できないブラウザ（iOS 18.4 より前の Safari）は MP4（AAC）で録音する。
// ビットレートは 32kbps を指定し、15 秒で止める（docs/frontend.md）。形式と上限は DEC-08（docs/api/v1/uploads.md）。
// 音声は Drop の中身なので、console に出さない（docs/logging-and-errors.md）。
// 形式の選び方・長さ・書き出しの検査（pickRecordingFormat・finishRecording など）はブラウザに依存しないので、
// node のテストで確かめる。録音そのもの（startRecording）はブラウザの MediaRecorder を使う。

// 録音できる長さの上限（ミリ秒）。サーバーの audio_duration_ms の上限と同じ（docs/api/v1/drops.md）。
export const AUDIO_MAX_DURATION_MS = 15_000;
// 録音のビットレート（要件定義書の 32kbps）。ブラウザによっては従わない。
export const AUDIO_BITS_PER_SECOND = 32_000;
// サーバーが受け付ける音声の上限（backend の upload.AudioMaxBytes。DEC-08 で決まった値）。
export const AUDIO_MAX_BYTES = 512 * 1024;

export type AudioContentType = "audio/webm" | "audio/mp4";

// 録音した音声。durationMs は POST /v1/drops の audio_duration_ms に送る長さ。
export type EncodedAudio = {
  blob: Blob;
  contentType: AudioContentType;
  durationMs: number;
};

// 下書きに持つ音声。url は再生用の object URL で、下書きから外すときに解放する（lib/post/draft.ts）。
export type DraftAudio = EncodedAudio & { url: string };

export type RecordingFormat = {
  // MediaRecorder に渡す形式。
  mimeType: string;
  // POST /v1/uploads に申告する形式。
  contentType: AudioContentType;
};

// 前から順に試す。WebM（Opus）を優先する（DEC-08）。
const RECORDING_FORMATS: readonly RecordingFormat[] = [
  { mimeType: "audio/webm;codecs=opus", contentType: "audio/webm" },
  { mimeType: "audio/mp4", contentType: "audio/mp4" },
];

// 録音に使う形式。どちらも録音できなければ null。
export function pickRecordingFormat(
  isTypeSupported: (mimeType: string) => boolean,
): RecordingFormat | null {
  return RECORDING_FORMATS.find((f) => isTypeSupported(f.mimeType)) ?? null;
}

// Blob.type（`audio/webm;codecs=opus` など）から、申告する形式を決める。許可していない形式なら null。
// パラメーターを除き、小文字にして比べる（サーバーと同じ）。
export function audioContentType(type: string): AudioContentType | null {
  const base = type.split(";")[0].trim().toLowerCase();
  return (
    RECORDING_FORMATS.find((f) => f.contentType === base)?.contentType ?? null
  );
}

// 録音した長さを、送れる範囲（1〜15000 ミリ秒）の整数にする。
export function clampDurationMs(ms: number): number {
  if (!Number.isFinite(ms)) return 1;
  return Math.min(AUDIO_MAX_DURATION_MS, Math.max(1, Math.round(ms)));
}

// 録れた断片をまとめる。空・許可していない形式・上限（512KB）を超えるなら null。
export function finishRecording(
  chunks: readonly Blob[],
  mimeType: string,
  elapsedMs: number,
): EncodedAudio | null {
  const blob = new Blob([...chunks], { type: mimeType });
  const contentType = audioContentType(blob.type);
  if (!contentType || blob.size === 0 || blob.size > AUDIO_MAX_BYTES) {
    return null;
  }
  return { blob, contentType, durationMs: clampDurationMs(elapsedMs) };
}

// 長さの表示（例：12 秒 → 「0:12」）。
export function formatSeconds(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds));
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;
}

// 録音できなかった理由。
// denied：マイクが許可されていない。unsupported：このブラウザ（端末）では録音できない。
export type RecordingError = "denied" | "unsupported";

export type Recording = {
  // 止めて、録れた音声を返す。録れていない・上限を超えたなら null。
  stop: () => Promise<EncodedAudio | null>;
  // 止めて、録れたものを捨てる。
  cancel: () => void;
};

export type RecordingStart =
  { ok: true; recording: Recording } | { ok: false; error: RecordingError };

// 録音を始める。マイクの許可を求めるので、利用者の操作から呼ぶ。例外は投げない。
// 止めたら（捨てたときも）すぐにマイクを解放する（端末のマイクの表示を消すため）。
export async function startRecording(): Promise<RecordingStart> {
  if (
    typeof MediaRecorder === "undefined" ||
    !navigator.mediaDevices?.getUserMedia
  ) {
    return { ok: false, error: "unsupported" };
  }
  const format = pickRecordingFormat((t) => MediaRecorder.isTypeSupported(t));
  if (!format) return { ok: false, error: "unsupported" };

  let stream: MediaStream;
  try {
    stream = await navigator.mediaDevices.getUserMedia({ audio: true });
  } catch (e) {
    const denied =
      e instanceof DOMException &&
      (e.name === "NotAllowedError" || e.name === "SecurityError");
    return { ok: false, error: denied ? "denied" : "unsupported" };
  }

  function release() {
    for (const track of stream.getTracks()) track.stop();
  }

  let recorder: MediaRecorder;
  try {
    recorder = new MediaRecorder(stream, {
      mimeType: format.mimeType,
      audioBitsPerSecond: AUDIO_BITS_PER_SECOND,
    });
    recorder.start();
  } catch {
    release();
    return { ok: false, error: "unsupported" };
  }

  const chunks: Blob[] = [];
  recorder.addEventListener("dataavailable", (e) => {
    if (e.data.size > 0) chunks.push(e.data);
  });
  const startedAt = performance.now();
  let done = false;

  return {
    ok: true,
    recording: {
      stop: () => {
        if (done) return Promise.resolve(null);
        done = true;
        // 長さは、止めると決めた時点までにする（stop のイベントは少し遅れて来る）。
        const elapsedMs = performance.now() - startedAt;
        return new Promise((resolve) => {
          recorder.addEventListener(
            "stop",
            () => {
              release();
              resolve(
                finishRecording(
                  chunks,
                  recorder.mimeType || format.mimeType,
                  elapsedMs,
                ),
              );
            },
            { once: true },
          );
          try {
            recorder.stop();
          } catch {
            release();
            resolve(null);
          }
        });
      },
      cancel: () => {
        if (done) return;
        done = true;
        try {
          if (recorder.state !== "inactive") recorder.stop();
        } catch {
          // 止められなくても、マイクは解放する。
        }
        release();
      },
    },
  };
}
