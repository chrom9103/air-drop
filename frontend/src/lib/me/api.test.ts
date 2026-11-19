import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createClient } from "../supabase/client";
import { agreeToGuidelines, fetchMe, updateNickname } from "./api";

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

function mockFetch(response: Response) {
  const fetchMock = vi.fn().mockResolvedValue(response);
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

function lastCall(fetchMock: ReturnType<typeof mockFetch>) {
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

    const { url, init, headers } = lastCall(fetchMock);
    expect(url).toBe(`${API_URL}/v1/me`);
    expect(init.method).toBe("GET");
    expect(headers.get("Authorization")).toBe("Bearer test-access-token");
  });

  it("agreeToGuidelines は POST /v1/me/guidelines-agreement を呼び、同意した後の状態を返す", async () => {
    const agreed = { ...me, guidelines_agreed: true };
    const fetchMock = mockFetch(jsonResponse(agreed));

    await expect(agreeToGuidelines()).resolves.toEqual({
      ok: true,
      me: agreed,
    });

    const { url, init } = lastCall(fetchMock);
    expect(url).toBe(`${API_URL}/v1/me/guidelines-agreement`);
    expect(init.method).toBe("POST");
  });

  it("updateNickname は PATCH /v1/me に JSON で nickname を送る", async () => {
    const named = { ...me, guidelines_agreed: true, nickname: "あおぞら" };
    const fetchMock = mockFetch(jsonResponse(named));

    await expect(updateNickname("あおぞら")).resolves.toEqual({
      ok: true,
      me: named,
    });

    const { url, init, headers } = lastCall(fetchMock);
    expect(url).toBe(`${API_URL}/v1/me`);
    expect(init.method).toBe("PATCH");
    expect(headers.get("Content-Type")).toBe("application/json");
    expect(JSON.parse(init.body as string)).toEqual({ nickname: "あおぞら" });
  });

  it("同意の前のニックネームの設定は 403 guidelines_required を返す", async () => {
    mockFetch(
      jsonResponse(
        { status: 403, code: "guidelines_required", detail: "詳細" },
        403,
      ),
    );

    await expect(updateNickname("あおぞら")).resolves.toEqual({
      ok: false,
      status: 403,
      code: "guidelines_required",
    });
  });

  it("範囲外のニックネームは 400 invalid_request を返す", async () => {
    mockFetch(jsonResponse({ status: 400, code: "invalid_request" }, 400));

    await expect(updateNickname("   ")).resolves.toEqual({
      ok: false,
      status: 400,
      code: "invalid_request",
    });
  });

  it("トークンが正しくなければ 401 unauthorized を返す", async () => {
    mockFetch(jsonResponse({ status: 401, code: "unauthorized" }, 401));

    await expect(fetchMe()).resolves.toEqual({
      ok: false,
      status: 401,
      code: "unauthorized",
    });
  });

  it("通信に失敗したら network_error を返す（例外の内容は返さない）", async () => {
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new Error("offline")));

    await expect(fetchMe()).resolves.toEqual({
      ok: false,
      status: undefined,
      code: "network_error",
    });
  });
});
