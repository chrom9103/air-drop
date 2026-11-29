import { beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api/client";
import { catchDrop, getDrop } from "@/lib/api/generated/drops/drops";
import { catchDropAt, dropFailure, fetchDrop } from "./api";

vi.mock("@/lib/api/generated/drops/drops", () => ({
  catchDrop: vi.fn(),
  getDrop: vi.fn(),
}));

// 座標・ID・中身はダミー値だけを使う。
const ID = "00000000-0000-4000-8000-00000000000a";
const drop = {
  id: ID,
  body_text: "あ",
  image_url: null,
  audio_url: null,
  audio_duration_ms: null,
  expires_at: "2026-01-02T00:00:00Z",
  display_name: "なまえ",
  is_mine: false,
  is_reported: false,
};
const signal = new AbortController().signal;

describe("catchDropAt", () => {
  beforeEach(() => {
    vi.mocked(catchDrop).mockReset();
  });

  it("現在地を付けて POST し、200 なら中身を返す", async () => {
    vi.mocked(catchDrop).mockResolvedValue({
      status: 200,
      data: drop,
      headers: new Headers(),
    });
    await expect(
      catchDropAt(ID, { lat: 1, lng: 2, accuracyM: 12 }, signal),
    ).resolves.toEqual({ ok: true, drop });
    expect(catchDrop).toHaveBeenCalledWith(
      ID,
      { position: { lat: 1, lng: 2, accuracy_m: 12 } },
      { signal },
    );
  });

  it("エラー応答なら code を返す", async () => {
    vi.mocked(catchDrop).mockResolvedValue({
      status: 422,
      data: { code: "out_of_range" },
      headers: new Headers(),
    } as Awaited<ReturnType<typeof catchDrop>>);
    await expect(
      catchDropAt(ID, { lat: 1, lng: 2, accuracyM: 12 }, signal),
    ).resolves.toEqual({ ok: false, code: "out_of_range" });
  });

  it("通信の失敗は投げずに code を返す", async () => {
    vi.mocked(catchDrop).mockRejectedValue(new ApiClientError("network_error"));
    await expect(
      catchDropAt(ID, { lat: 1, lng: 2, accuracyM: 12 }, signal),
    ).resolves.toEqual({ ok: false, code: "network_error" });
  });
});

describe("fetchDrop", () => {
  beforeEach(() => {
    vi.mocked(getDrop).mockReset();
  });

  it("200 なら中身を返す", async () => {
    vi.mocked(getDrop).mockResolvedValue({
      status: 200,
      data: drop,
      headers: new Headers(),
    });
    await expect(fetchDrop(ID, signal)).resolves.toEqual({ ok: true, drop });
    expect(getDrop).toHaveBeenCalledWith(ID, { signal });
  });

  it("404 なら not_found を返す", async () => {
    vi.mocked(getDrop).mockResolvedValue({
      status: 404,
      data: { code: "not_found" },
      headers: new Headers(),
    } as Awaited<ReturnType<typeof getDrop>>);
    await expect(fetchDrop(ID, signal)).resolves.toEqual({
      ok: false,
      code: "not_found",
    });
  });

  it("想定外の例外は code なしで返す", async () => {
    vi.mocked(getDrop).mockRejectedValue(new Error("x"));
    await expect(fetchDrop(ID, signal)).resolves.toEqual({
      ok: false,
      code: undefined,
    });
  });
});

describe("dropFailure", () => {
  it.each([
    ["unauthorized", { kind: "login" }],
    ["guidelines_required", { kind: "onboarding" }],
    ["not_found", { kind: "gone" }],
    ["out_of_range", { kind: "far" }],
    [
      "low_accuracy",
      {
        kind: "blocked",
        message: "位置がはっきりしません。窓際か屋外で試してください",
      },
    ],
    [
      "out_of_campus",
      { kind: "blocked", message: "相模原キャンパスの中で使えます" },
    ],
    [
      "rate_limited",
      { kind: "retry", message: "少し待ってから試してください" },
    ],
    [
      undefined,
      {
        kind: "retry",
        message: "エラーが起きました。少し待ってから試してください",
      },
    ],
  ])("%s の行き先", (code, failure) => {
    expect(dropFailure(code)).toEqual(failure);
  });
});
