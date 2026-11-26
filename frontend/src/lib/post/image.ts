// 投稿（C1）に添える写真の圧縮（FE-12、docs/pages/post.md）。
// 長い辺を IMAGE_MAX_EDGE_PX まで縮め、WebP で書き出す。Safari は WebP を書き出せず PNG になるので、
// そのときは JPEG で書き出し直す（docs/frontend.md）。形式と上限は DEC-08（docs/api/v1/uploads.md）。
// 写真は Drop の中身なので、console に出さない（docs/logging-and-errors.md）。
// 大きさと書き出しの選び方（fitSize・encodeImage）はブラウザに依存しないので、node のテストで確かめる。

import {
  IMAGE_MAX_EDGE_PX,
  IMAGE_QUALITY_STEPS,
  IMAGE_TARGET_BYTES,
} from "./config";

// サーバーが受け付ける画像の上限（backend の upload.ImageMaxBytes。DEC-08 で決まった値）。
export const IMAGE_MAX_BYTES = 1024 * 1024;

export type ImageContentType = "image/webp" | "image/jpeg";

export type EncodedImage = { blob: Blob; contentType: ImageContentType };

// 下書きに持つ写真。url は表示用の object URL で、下書きから外すときに解放する（lib/post/draft.ts）。
export type DraftImage = EncodedImage & { url: string };

// 縦横比を保ったまま、長い辺が maxEdge 以下になる大きさ。小さい写真は拡大しない。
export function fitSize(
  width: number,
  height: number,
  maxEdge: number,
): { width: number; height: number } {
  const scale = Math.min(1, maxEdge / Math.max(width, height));
  return {
    width: Math.max(1, Math.round(width * scale)),
    height: Math.max(1, Math.round(height * scale)),
  };
}

// 指定した形式・画質で書き出す。書き出せなければ null（canvas.toBlob と同じ）。
export type ImageEncoder = (
  type: string,
  quality: number,
) => Promise<Blob | null>;

// 画質を下げながら書き出し、目標のサイズ以下になった最初のものを返す。
// 最後の画質でも目標を超えたら、それを使う。上限（1MB）を超える・書き出せないなら null。
// WebP を指定して別の形式（Safari では PNG）が出てきたら、JPEG に切り替える。
export async function encodeImage(
  encode: ImageEncoder,
): Promise<EncodedImage | null> {
  let contentType: ImageContentType = "image/webp";
  let result: Blob | null = null;
  for (const quality of IMAGE_QUALITY_STEPS) {
    let blob = await encode(contentType, quality);
    if (blob && contentType === "image/webp" && blob.type !== "image/webp") {
      contentType = "image/jpeg";
      blob = await encode(contentType, quality);
    }
    if (!blob || blob.type !== contentType) return null;
    result = blob;
    if (blob.size <= IMAGE_TARGET_BYTES) break;
  }
  if (!result || result.size > IMAGE_MAX_BYTES) return null;
  return { blob: result, contentType };
}

// 選んだ写真を縮めて書き出す。読めない（対応していない形式など）・上限を超えるなら null。
// 向きは写真の情報（EXIF）に従う。透明な部分は白で塗る（JPEG では黒になるため）。
export async function compressImage(file: Blob): Promise<DraftImage | null> {
  let bitmap: ImageBitmap;
  try {
    bitmap = await createImageBitmap(file, { imageOrientation: "from-image" });
  } catch {
    return null;
  }
  try {
    const { width, height } = fitSize(
      bitmap.width,
      bitmap.height,
      IMAGE_MAX_EDGE_PX,
    );
    const canvas = document.createElement("canvas");
    canvas.width = width;
    canvas.height = height;
    const context = canvas.getContext("2d");
    if (!context) return null;
    context.fillStyle = "#FFFFFF";
    context.fillRect(0, 0, width, height);
    context.drawImage(bitmap, 0, 0, width, height);
    const encoded = await encodeImage(
      (type, quality) =>
        new Promise((resolve) => canvas.toBlob(resolve, type, quality)),
    );
    if (!encoded) return null;
    return { ...encoded, url: URL.createObjectURL(encoded.blob) };
  } catch {
    return null;
  } finally {
    bitmap.close();
  }
}
