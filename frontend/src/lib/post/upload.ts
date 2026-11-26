// 写真を Storage へアップロードする（FE-12、docs/pages/post.md の C1 の手順 4）。
// POST /v1/uploads で署名付き URL をもらい、縮めたファイルをその URL へ直接 PUT する（docs/api/v1/uploads.md）。
// 署名付き URL は Supabase Storage の URL なので、Bearer を付けない（docs/frontend.md §2）。
// 署名付き URL・パス・写真は秘密情報・個人情報なので、console に出さない（docs/logging-and-errors.md）。
// 失敗の詳細は返さず、画面に出せる code だけを返す（lib/api/client.ts）。

import { ApiClientError } from "@/lib/api/client";
import { createUpload } from "@/lib/api/generated/uploads/uploads";
import { UPLOAD_TIMEOUT_MS } from "./config";
import type { EncodedImage } from "./image";

export type UploadOutcome =
  | { ok: true; path: string }
  // code は docs/api/README.md §5 のエラーコード（通信の失敗は network_error）。分からなければ undefined。
  | { ok: false; code: string | undefined };

// アップロードし終えた写真のパス。置くのに失敗して送り直すとき、同じ写真をもう一度アップロードしない。
// 写真（Blob）を下書きから外せば、ここからも消える。
const uploadedPaths = new WeakMap<Blob, string>();

// 写真をアップロードし、POST /v1/drops に渡すパスを返す。例外も失敗として返し、投げない。
export async function uploadImage(image: EncodedImage): Promise<UploadOutcome> {
  const cached = uploadedPaths.get(image.blob);
  if (cached) return { ok: true, path: cached };

  let path: string;
  let uploadUrl: string;
  try {
    const res = await createUpload({
      kind: "image",
      content_type: image.contentType,
      size_bytes: image.blob.size,
    });
    if (res.status !== 200) return { ok: false, code: res.data.code };
    path = res.data.path;
    uploadUrl = res.data.upload_url;
  } catch (e) {
    return {
      ok: false,
      code: e instanceof ApiClientError ? e.code : undefined,
    };
  }

  try {
    const res = await fetch(uploadUrl, {
      method: "PUT",
      headers: { "Content-Type": image.contentType },
      body: image.blob,
      signal: AbortSignal.timeout(UPLOAD_TIMEOUT_MS),
    });
    // Storage が断った理由（期限切れなど）は画面で分けないので、共通の文言にする。
    if (!res.ok) return { ok: false, code: undefined };
  } catch {
    return { ok: false, code: "network_error" };
  }

  uploadedPaths.set(image.blob, path);
  return { ok: true, path };
}
