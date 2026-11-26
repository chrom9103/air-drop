import { beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api/client";
import { placeDrop } from "@/lib/api/generated/drops/drops";
import type { DraftAudio } from "./audio";
import type { DraftImage } from "./image";
import {
  buildPlaceRequest,
  placeDraft,
  placeFailure,
  sendPlace,
} from "./place";
import { uploadAudio, uploadImage } from "./upload";

vi.mock("@/lib/api/generated/drops/drops", () => ({
  placeDrop: vi.fn(),
}));

vi.mock("./upload", () => ({
  uploadImage: vi.fn(),
  uploadAudio: vi.fn(),
}));

// 座標・本文・ハンドルネームはダミー値だけを使う。
const position = { lat: 1, lng: 2, accuracyM: 12 };

describe("buildPlaceRequest", () => {
  it("本文は入力のまま、ハンドルネームは前後の空白を除いて送る", () => {
    expect(
      buildPlaceRequest(
        { bodyText: " あ\n", handleName: " い " },
        position,
        null,
      ),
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
      buildPlaceRequest({ bodyText: "あ", handleName: "  " }, position, null)
        ?.handle_name,
    ).toBeNull();
  });

  it.each([
    { bodyText: "", handleName: "" },
    { bodyText: "あ".repeat(141), handleName: "" },
    { bodyText: "あ", handleName: "あ".repeat(17) },
  ])("送れない下書き（%j）なら null", (draft) => {
    expect(buildPlaceRequest(draft, position, null)).toBeNull();
  });

  it("写真があれば、本文がなくても送れる（本文は null）", () => {
    const request = buildPlaceRequest(
      { bodyText: " ", handleName: "" },
      position,
      "u/p.webp",
    );
    expect(request?.body_text).toBeNull();
    expect(request?.image_path).toBe("u/p.webp");
  });

  it("音声があれば、本文がなくても送れる（パスと長さを付ける）", () => {
    const request = buildPlaceRequest(
      { bodyText: "", handleName: "" },
      position,
      null,
      { path: "u/a.webm", durationMs: 12000 },
    );
    expect(request?.body_text).toBeNull();
    expect(request?.audio_path).toBe("u/a.webm");
    expect(request?.audio_duration_ms).toBe(12000);
  });

  it("写真があっても、本文が上限を超えていれば null", () => {
    expect(
      buildPlaceRequest(
        { bodyText: "あ".repeat(141), handleName: "" },
        position,
        "u/p.webp",
      ),
    ).toBeNull();
  });
});

describe("sendPlace", () => {
  beforeEach(() => {
    vi.mocked(placeDrop).mockReset();
  });

  const request = buildPlaceRequest(
    { bodyText: "あ", handleName: "" },
    position,
    null,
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

describe("placeDraft", () => {
  beforeEach(() => {
    vi.mocked(placeDrop).mockReset();
    vi.mocked(uploadImage).mockReset();
    vi.mocked(uploadAudio).mockReset();
  });

  const audio: DraftAudio = {
    blob: new Blob([], { type: "audio/webm" }),
    contentType: "audio/webm",
    durationMs: 9000,
    url: "blob:y",
  };

  const image: DraftImage = {
    blob: new Blob([], { type: "image/webp" }),
    contentType: "image/webp",
    url: "blob:x",
  };
  const result = { id: "x", expires_at: "2026-01-01T00:00:00Z" };

  it("写真がなければ、アップロードせずに置く", async () => {
    vi.mocked(placeDrop).mockResolvedValue({
      status: 201,
      data: result,
      headers: new Headers(),
    });
    await expect(
      placeDraft(
        { bodyText: "あ", handleName: "", image: null, audio: null },
        position,
      ),
    ).resolves.toEqual({ ok: true, result });
    expect(uploadImage).not.toHaveBeenCalled();
    expect(vi.mocked(placeDrop).mock.calls[0][0].image_path).toBeNull();
  });

  it("写真があれば、アップロードしたパスを付けて置く", async () => {
    vi.mocked(uploadImage).mockResolvedValue({ ok: true, path: "u/p.webp" });
    vi.mocked(placeDrop).mockResolvedValue({
      status: 201,
      data: result,
      headers: new Headers(),
    });
    await expect(
      placeDraft(
        { bodyText: "", handleName: "", image, audio: null },
        position,
      ),
    ).resolves.toEqual({ ok: true, result });
    expect(uploadImage).toHaveBeenCalledWith(image);
    const request = vi.mocked(placeDrop).mock.calls[0][0];
    expect(request.image_path).toBe("u/p.webp");
    expect(request.body_text).toBeNull();
  });

  it("アップロードに失敗したら、置かずにその code を返す", async () => {
    vi.mocked(uploadImage).mockResolvedValue({
      ok: false,
      code: "network_error",
    });
    await expect(
      placeDraft(
        { bodyText: "あ", handleName: "", image, audio: null },
        position,
      ),
    ).resolves.toEqual({ ok: false, code: "network_error" });
    expect(placeDrop).not.toHaveBeenCalled();
  });

  it("写真と音声があれば、写真・音声の順にアップロードし、両方のパスと長さを付けて置く", async () => {
    const order: string[] = [];
    vi.mocked(uploadImage).mockImplementation(async () => {
      order.push("image");
      return { ok: true, path: "u/p.webp" };
    });
    vi.mocked(uploadAudio).mockImplementation(async () => {
      order.push("audio");
      return { ok: true, path: "u/a.webm" };
    });
    vi.mocked(placeDrop).mockResolvedValue({
      status: 201,
      data: result,
      headers: new Headers(),
    });
    await expect(
      placeDraft({ bodyText: "", handleName: "", image, audio }, position),
    ).resolves.toEqual({ ok: true, result });
    expect(order).toEqual(["image", "audio"]);
    expect(uploadAudio).toHaveBeenCalledWith(audio);
    const request = vi.mocked(placeDrop).mock.calls[0][0];
    expect(request.image_path).toBe("u/p.webp");
    expect(request.audio_path).toBe("u/a.webm");
    expect(request.audio_duration_ms).toBe(9000);
  });

  it("音声のアップロードに失敗したら、置かずにその code を返す", async () => {
    vi.mocked(uploadAudio).mockResolvedValue({ ok: false, code: undefined });
    await expect(
      placeDraft(
        { bodyText: "あ", handleName: "", image: null, audio },
        position,
      ),
    ).resolves.toEqual({ ok: false, code: undefined });
    expect(placeDrop).not.toHaveBeenCalled();
  });

  it("送れない下書きなら、invalid_request で返す", async () => {
    await expect(
      placeDraft(
        { bodyText: "", handleName: "", image: null, audio: null },
        position,
      ),
    ).resolves.toEqual({ ok: false, code: "invalid_request" });
    expect(placeDrop).not.toHaveBeenCalled();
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
