import { describe, expect, it } from "vitest";
import {
  AUDIO_MAX_BYTES,
  audioContentType,
  clampDurationMs,
  finishRecording,
  formatSeconds,
  pickRecordingFormat,
} from "./audio";

// 音声はダミーのバイト列だけを使う。

describe("pickRecordingFormat", () => {
  it("WebM（Opus）で録音できれば、それを使う", () => {
    expect(pickRecordingFormat(() => true)).toEqual({
      mimeType: "audio/webm;codecs=opus",
      contentType: "audio/webm",
    });
  });

  it("WebM で録音できなければ（iOS 18.4 より前の Safari）、MP4 を使う", () => {
    expect(pickRecordingFormat((t) => t === "audio/mp4")).toEqual({
      mimeType: "audio/mp4",
      contentType: "audio/mp4",
    });
  });

  it("どちらも録音できなければ null", () => {
    expect(pickRecordingFormat(() => false)).toBeNull();
  });
});

describe("audioContentType", () => {
  it.each([
    ["audio/webm;codecs=opus", "audio/webm"],
    ["audio/webm", "audio/webm"],
    ["Audio/MP4; codecs=mp4a.40.2", "audio/mp4"],
  ])("%s はパラメーターを除いて %s にする", (type, expected) => {
    expect(audioContentType(type)).toBe(expected);
  });

  it.each(["audio/ogg;codecs=opus", "video/webm", ""])(
    "許可していない形式（%j）は null",
    (type) => {
      expect(audioContentType(type)).toBeNull();
    },
  );
});

describe("clampDurationMs", () => {
  it("整数に丸める", () => {
    expect(clampDurationMs(1234.6)).toBe(1235);
  });

  it("15 秒を超えたら 15000 にする（サーバーの上限）", () => {
    expect(clampDurationMs(15_040)).toBe(15_000);
  });

  it.each([0, -5, Number.NaN])("1 未満や数でない値（%s）は 1 にする", (ms) => {
    expect(clampDurationMs(ms)).toBe(1);
  });
});

describe("finishRecording", () => {
  it("断片をまとめ、形式と長さを付ける", () => {
    const chunks = [
      new Blob([new Uint8Array(3)]),
      new Blob([new Uint8Array(4)]),
    ];
    const audio = finishRecording(chunks, "audio/webm;codecs=opus", 12_000.4);
    expect(audio?.blob.size).toBe(7);
    expect(audio?.contentType).toBe("audio/webm");
    expect(audio?.durationMs).toBe(12_000);
  });

  it("何も録れていなければ null", () => {
    expect(finishRecording([], "audio/webm", 1000)).toBeNull();
  });

  it("上限（512KB）を超えたら null", () => {
    const chunks = [new Blob([new Uint8Array(AUDIO_MAX_BYTES + 1)])];
    expect(finishRecording(chunks, "audio/mp4", 1000)).toBeNull();
  });

  it("上限ちょうどは通す", () => {
    const chunks = [new Blob([new Uint8Array(AUDIO_MAX_BYTES)])];
    expect(finishRecording(chunks, "audio/mp4", 1000)?.blob.size).toBe(
      AUDIO_MAX_BYTES,
    );
  });

  it("許可していない形式なら null", () => {
    const chunks = [new Blob([new Uint8Array(3)])];
    expect(finishRecording(chunks, "audio/ogg", 1000)).toBeNull();
  });
});

describe("formatSeconds", () => {
  it.each([
    [0, "0:00"],
    [5.9, "0:05"],
    [15, "0:15"],
    [75, "1:15"],
  ])("%s 秒は %s", (s, expected) => {
    expect(formatSeconds(s)).toBe(expected);
  });
});
