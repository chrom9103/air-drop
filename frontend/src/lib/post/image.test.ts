import { describe, expect, it, vi } from "vitest";
import { IMAGE_QUALITY_STEPS, IMAGE_TARGET_BYTES } from "./config";
import {
  encodeImage,
  fitSize,
  IMAGE_MAX_BYTES,
  type ImageEncoder,
} from "./image";

// 写真の中身は使わず、大きさと形式だけを持つダミーの Blob で確かめる。
function fakeBlob(type: string, size: number): Blob {
  return new Blob([new Uint8Array(size)], { type });
}

describe("fitSize", () => {
  it("横長は横を上限に合わせ、縦横比を保つ", () => {
    expect(fitSize(4032, 3024, 1080)).toEqual({ width: 1080, height: 810 });
  });

  it("縦長は縦を上限に合わせる", () => {
    expect(fitSize(3024, 4032, 1080)).toEqual({ width: 810, height: 1080 });
  });

  it("上限より小さい写真は拡大しない", () => {
    expect(fitSize(640, 480, 1080)).toEqual({ width: 640, height: 480 });
  });

  it("極端に細長くても 1px より小さくしない", () => {
    expect(fitSize(10000, 2, 1080)).toEqual({ width: 1080, height: 1 });
  });
});

describe("encodeImage", () => {
  it("WebP で書き出せて目標以下なら、最初の画質で決める", async () => {
    const encode = vi.fn<ImageEncoder>(async (type) => fakeBlob(type, 1000));
    const result = await encodeImage(encode);
    expect(result?.contentType).toBe("image/webp");
    expect(result?.blob.size).toBe(1000);
    expect(encode).toHaveBeenCalledTimes(1);
    expect(encode).toHaveBeenCalledWith("image/webp", IMAGE_QUALITY_STEPS[0]);
  });

  it("WebP を指定して PNG が出てきたら（Safari）、JPEG で書き出し直す", async () => {
    const encode = vi.fn<ImageEncoder>(async (type) =>
      type === "image/webp"
        ? fakeBlob("image/png", 1000)
        : fakeBlob(type, 1000),
    );
    const result = await encodeImage(encode);
    expect(result?.contentType).toBe("image/jpeg");
    expect(encode.mock.calls.map((c) => c[0])).toEqual([
      "image/webp",
      "image/jpeg",
    ]);
  });

  it("目標を超える間は画質を下げ、目標以下になったものを使う", async () => {
    const sizes = [IMAGE_TARGET_BYTES * 2, IMAGE_TARGET_BYTES, 1];
    let calls = 0;
    const encode = vi.fn<ImageEncoder>(async (type) =>
      fakeBlob(type, sizes[calls++]),
    );
    const result = await encodeImage(encode);
    expect(result?.blob.size).toBe(IMAGE_TARGET_BYTES);
    expect(encode.mock.calls.map((c) => c[1])).toEqual(
      IMAGE_QUALITY_STEPS.slice(0, 2),
    );
  });

  it("最後の画質でも目標を超えたら、上限以下ならそれを使う", async () => {
    const encode = vi.fn<ImageEncoder>(async (type) =>
      fakeBlob(type, IMAGE_TARGET_BYTES + 1),
    );
    const result = await encodeImage(encode);
    expect(result?.blob.size).toBe(IMAGE_TARGET_BYTES + 1);
    expect(encode).toHaveBeenCalledTimes(IMAGE_QUALITY_STEPS.length);
  });

  it("最後の画質でも上限（1MB）を超えたら null", async () => {
    const encode = vi.fn<ImageEncoder>(async (type) =>
      fakeBlob(type, IMAGE_MAX_BYTES + 1),
    );
    await expect(encodeImage(encode)).resolves.toBeNull();
  });

  it("書き出せなければ null", async () => {
    await expect(encodeImage(async () => null)).resolves.toBeNull();
  });

  it("JPEG でも指定と違う形式が出てきたら null", async () => {
    const encode = vi.fn<ImageEncoder>(async () => fakeBlob("image/png", 1000));
    await expect(encodeImage(encode)).resolves.toBeNull();
  });
});
