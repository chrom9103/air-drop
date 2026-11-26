import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "@/lib/api/client";
import { createUpload } from "@/lib/api/generated/uploads/uploads";
import type { EncodedAudio } from "./audio";
import type { EncodedImage } from "./image";
import { uploadAudio, uploadImage } from "./upload";

vi.mock("@/lib/api/generated/uploads/uploads", () => ({
  createUpload: vi.fn(),
}));

// URL・パス・写真はダミー値だけを使う。
const ticket = {
  path: "user/file.webp",
  upload_url: "https://storage.test/upload",
  expires_at: "2026-01-01T00:00:00Z",
};

function fakeImage(): EncodedImage {
  return {
    blob: new Blob([new Uint8Array(10)], { type: "image/webp" }),
    contentType: "image/webp",
  };
}

const fetchMock = vi.fn<typeof fetch>();

beforeEach(() => {
  vi.mocked(createUpload).mockReset();
  fetchMock.mockReset();
  vi.stubGlobal("fetch", fetchMock);
});

afterEach(() => {
  vi.unstubAllGlobals();
});

function ticketResponse() {
  return { status: 200 as const, data: ticket, headers: new Headers() };
}

describe("uploadImage", () => {
  it("署名付き URL をもらい、形式とサイズを申告して、Bearer なしで PUT する", async () => {
    vi.mocked(createUpload).mockResolvedValue(ticketResponse());
    fetchMock.mockResolvedValue(new Response(null, { status: 200 }));
    const image = fakeImage();

    await expect(uploadImage(image)).resolves.toEqual({
      ok: true,
      path: ticket.path,
    });
    expect(createUpload).toHaveBeenCalledWith({
      kind: "image",
      content_type: "image/webp",
      size_bytes: 10,
    });
    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [url, init] = fetchMock.mock.calls[0];
    expect(url).toBe(ticket.upload_url);
    expect(init?.method).toBe("PUT");
    expect(init?.body).toBe(image.blob);
    expect(init?.headers).toEqual({ "Content-Type": "image/webp" });
  });

  it("アップロードし終えた写真は、もう一度アップロードしない", async () => {
    vi.mocked(createUpload).mockResolvedValue(ticketResponse());
    fetchMock.mockResolvedValue(new Response(null, { status: 200 }));
    const image = fakeImage();

    await uploadImage(image);
    await expect(uploadImage(image)).resolves.toEqual({
      ok: true,
      path: ticket.path,
    });
    expect(createUpload).toHaveBeenCalledTimes(1);
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });

  it("URL の発行がエラー応答なら、その code を返し、PUT しない", async () => {
    vi.mocked(createUpload).mockResolvedValue({
      status: 400,
      data: { code: "invalid_request" },
      headers: new Headers(),
    } as Awaited<ReturnType<typeof createUpload>>);

    await expect(uploadImage(fakeImage())).resolves.toEqual({
      ok: false,
      code: "invalid_request",
    });
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("URL の発行で通信に失敗したら、network_error を返す", async () => {
    vi.mocked(createUpload).mockRejectedValue(
      new ApiClientError("network_error"),
    );
    await expect(uploadImage(fakeImage())).resolves.toEqual({
      ok: false,
      code: "network_error",
    });
  });

  it("PUT の通信に失敗したら network_error を返し、次は最初からやり直す", async () => {
    vi.mocked(createUpload).mockResolvedValue(ticketResponse());
    fetchMock.mockRejectedValueOnce(new TypeError("x"));
    const image = fakeImage();

    await expect(uploadImage(image)).resolves.toEqual({
      ok: false,
      code: "network_error",
    });
    fetchMock.mockResolvedValue(new Response(null, { status: 200 }));
    await expect(uploadImage(image)).resolves.toEqual({
      ok: true,
      path: ticket.path,
    });
    expect(createUpload).toHaveBeenCalledTimes(2);
  });

  it("Storage が断ったら、code なしで返す", async () => {
    vi.mocked(createUpload).mockResolvedValue(ticketResponse());
    fetchMock.mockResolvedValue(new Response(null, { status: 400 }));
    await expect(uploadImage(fakeImage())).resolves.toEqual({
      ok: false,
      code: undefined,
    });
  });
});

describe("uploadAudio", () => {
  it("kind を audio にし、録音した形式を申告して PUT する", async () => {
    vi.mocked(createUpload).mockResolvedValue(ticketResponse());
    fetchMock.mockResolvedValue(new Response(null, { status: 200 }));
    const audio: EncodedAudio = {
      blob: new Blob([new Uint8Array(20)], { type: "audio/mp4" }),
      contentType: "audio/mp4",
      durationMs: 3000,
    };

    await expect(uploadAudio(audio)).resolves.toEqual({
      ok: true,
      path: ticket.path,
    });
    expect(createUpload).toHaveBeenCalledWith({
      kind: "audio",
      content_type: "audio/mp4",
      size_bytes: 20,
    });
    const [, init] = fetchMock.mock.calls[0];
    expect(init?.body).toBe(audio.blob);
    expect(init?.headers).toEqual({ "Content-Type": "audio/mp4" });
  });
});
