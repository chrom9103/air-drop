import { beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api/client";
import { placeDrop } from "@/lib/api/generated/drops/drops";
import { buildPlaceRequest, placeFailure, sendPlace } from "./place";

vi.mock("@/lib/api/generated/drops/drops", () => ({
  placeDrop: vi.fn(),
}));

// 座標・本文・ハンドルネームはダミー値だけを使う。
const position = { lat: 1, lng: 2, accuracyM: 12 };

describe("buildPlaceRequest", () => {
  it("本文は入力のまま、ハンドルネームは前後の空白を除いて送る", () => {
    expect(
      buildPlaceRequest({ bodyText: " あ\n", handleName: " い " }, position),
    ).toEqual({
      position: { lat: 1, lng: 2, accuracy_m: 12 },
      handle_name: "い",
      body_text: " あ\n",
      image_path: null,
      audio_path: null,
      audio_duration_ms: null,
    });
  });

  it("ハンドルネームが空欄なら null（ニックネームで投稿される）", () => {
    expect(
      buildPlaceRequest({ bodyText: "あ", handleName: "  " }, position)
        ?.handle_name,
    ).toBeNull();
  });

  it.each([
    { bodyText: "", handleName: "" },
    { bodyText: "あ".repeat(141), handleName: "" },
    { bodyText: "あ", handleName: "あ".repeat(17) },
  ])("送れない下書き（%j）なら null", (draft) => {
    expect(buildPlaceRequest(draft, position)).toBeNull();
  });
});

describe("sendPlace", () => {
  beforeEach(() => {
    vi.mocked(placeDrop).mockReset();
  });

  const request = buildPlaceRequest(
    { bodyText: "あ", handleName: "" },
    position,
  )!;

  it("201 なら結果を返す", async () => {
    const result = { id: "x", expires_at: "2026-01-01T00:00:00Z" };
    vi.mocked(placeDrop).mockResolvedValue({
      status: 201,
      data: result,
      headers: new Headers(),
    });
    await expect(sendPlace(request)).resolves.toEqual({ ok: true, result });
    expect(placeDrop).toHaveBeenCalledWith(request);
  });

  it("エラー応答なら code を返す", async () => {
    vi.mocked(placeDrop).mockResolvedValue({
      status: 422,
      data: { code: "out_of_campus" },
      headers: new Headers(),
    } as Awaited<ReturnType<typeof placeDrop>>);
    await expect(sendPlace(request)).resolves.toEqual({
      ok: false,
      code: "out_of_campus",
    });
  });

  it("通信の失敗は投げずに code を返す", async () => {
    vi.mocked(placeDrop).mockRejectedValue(new ApiClientError("network_error"));
    await expect(sendPlace(request)).resolves.toEqual({
      ok: false,
      code: "network_error",
    });
  });

  it("想定外の例外は code なしで返す", async () => {
    vi.mocked(placeDrop).mockRejectedValue(new Error("x"));
    await expect(sendPlace(request)).resolves.toEqual({
      ok: false,
      code: undefined,
    });
  });
});

describe("placeFailure", () => {
  it("401 はログインへ戻す", () => {
    expect(placeFailure("unauthorized")).toEqual({ kind: "login" });
  });

  it.each(["nickname_required", "guidelines_required"])(
    "%s は A4 を出す",
    (code) => {
      expect(placeFailure(code)).toEqual({ kind: "onboarding" });
    },
  );

  it("400 は入力の段階に戻す", () => {
    expect(placeFailure("invalid_request")).toEqual({
      kind: "input",
      message: "入力内容を確認してください",
    });
  });

  it.each([
    ["low_accuracy", "位置がはっきりしません。窓際か屋外で試してください"],
    ["out_of_campus", "相模原キャンパスの中で使えます"],
    ["rate_limited", "少し待ってから試してください"],
    ["network_error", "通信できませんでした。少し待ってから試してください"],
  ])("%s は P2 のまま、もう一度送れるようにする", (code, message) => {
    expect(placeFailure(code)).toEqual({ kind: "retry", message });
  });

  it("code が分からなければ、P2 のまま共通の文言を出す", () => {
    expect(placeFailure(undefined)).toEqual({
      kind: "retry",
      message: "エラーが起きました。少し待ってから試してください",
    });
  });
});
