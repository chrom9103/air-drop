import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createClient } from "../supabase/client";
import {
  agreeToGuidelines,
  deleteAccount,
  fetchMe,
  updateNickname,
} from "./api";

vi.mock("../supabase/client", () => ({
  createClient: vi.fn(),
}));

const API_URL = "http://localhost:8080";

const me = {
  role: "user",
  nickname: null,
  guidelines_agreed: false,
  suspended: false,
  o2: { ready: true, ready_at: null },
};

function mockFetch(response: Response | Error) {
  const fetchMock =
    response instanceof Error
      ? vi.fn().mockRejectedValue(response)
      : vi.fn().mockResolvedValue(response);
  vi.stubGlobal("fetch", fetchMock);
  return fetchMock;
}

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: {
      "Content-Type":
        status >= 400 ? "application/problem+json" : "application/json",
    },
  });
}

function firstCall(fetchMock: ReturnType<typeof mockFetch>) {
  const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
  return { url, init, headers: new Headers(init.headers) };
}

describe("API-01（/v1/me）の通信", () => {
  beforeEach(() => {
    vi.stubEnv("NEXT_PUBLIC_API_URL", API_URL);
    vi.mocked(createClient).mockReturnValue({
      auth: {
        getSession: vi.fn().mockResolvedValue({
          data: { session: { access_token: "test-access-token" } },
          error: null,
        }),
      },
    } as never);
  });

  afterEach(() => {
    vi.unstubAllEnvs();
    vi.unstubAllGlobals();
    vi.clearAllMocks();
  });

  it("fetchMe は GET /v1/me を Bearer 付きで呼び、自分の状態を返す", async () => {
    const fetchMock = mockFetch(jsonResponse(me));

    await expect(fetchMe()).resolves.toEqual({ ok: true, me });

    const { url, init, headers } = firstCall(fetchMock);
    expect(url).toBe(`${API_URL}/v1/me`);
    expect(init.method).toBe("GET");
    expect(headers.get("Authorization")).toBe("Bearer test-access-token");
  });

  it("agreeToGuidelines は POST /v1/me/guidelines-agreement を呼ぶ", async () => {
    const fetchMock = mockFetch(
      jsonResponse({ ...me, guidelines_agreed: true }),
    );

    await expect(agreeToGuidelines()).resolves.toEqual({
      ok: true,
      me: { ...me, guidelines_agreed: true },
    });

    const { url, init } = firstCall(fetchMock);
    expect(url).toBe(`${API_URL}/v1/me/guidelines-agreement`);
    expect(init.method).toBe("POST");
  });

  it("updateNickname は PATCH /v1/me にニックネームを JSON で送る", async () => {
    const fetchMock = mockFetch(jsonResponse({ ...me, nickname: "あおぞら" }));

    await expect(updateNickname("あおぞら")).resolves.toEqual({
      ok: true,
      me: { ...me, nickname: "あおぞら" },
    });

    const { url, init, headers } = firstCall(fetchMock);
    expect(url).toBe(`${API_URL}/v1/me`);
    expect(init.method).toBe("PATCH");
    expect(headers.get("Content-Type")).toBe("application/json");
    expect(JSON.parse(init.body as string)).toEqual({ nickname: "あおぞら" });
  });

  it("エラーの応答は、code だけを返す", async () => {
    mockFetch(
      jsonResponse(
        { status: 403, code: "guidelines_required", detail: "secret detail" },
        403,
      ),
    );

    await expect(updateNickname("あおぞら")).resolves.toEqual({
      ok: false,
      code: "guidelines_required",
    });
  });

  it("通信の失敗は、例外を投げずに network_error を返す", async () => {
    mockFetch(new TypeError("Failed to fetch"));

    await expect(fetchMe()).resolves.toEqual({
      ok: false,
      code: "network_error",
    });
  });

  it("deleteAccount は DELETE /v1/me を呼び、204 なら成功を返す", async () => {
    const fetchMock = mockFetch(new Response(null, { status: 204 }));

    await expect(deleteAccount()).resolves.toEqual({ ok: true });

    const { url, init, headers } = firstCall(fetchMock);
    expect(url).toBe(`${API_URL}/v1/me`);
    expect(init.method).toBe("DELETE");
    expect(headers.get("Authorization")).toBe("Bearer test-access-token");
  });

  it("deleteAccount は、404 のとき code だけを返す", async () => {
    mockFetch(
      jsonResponse({ status: 404, code: "not_found", detail: "secret" }, 404),
    );

    await expect(deleteAccount()).resolves.toEqual({
      ok: false,
      code: "not_found",
    });
  });

  it("deleteAccount は、通信の失敗でも例外を投げずに network_error を返す", async () => {
    mockFetch(new TypeError("Failed to fetch"));

    await expect(deleteAccount()).resolves.toEqual({
      ok: false,
      code: "network_error",
    });
  });
});
