import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createClient } from "../supabase/client";
import { ApiClientError, customFetch } from "./client";
import { getErrorMessage } from "./error-messages";
import { getGetHealthUrl, getHealth } from "./generated/health/health";

vi.mock("../supabase/client", () => ({
  createClient: vi.fn(),
}));

const API_URL = "http://localhost:8080";

function mockSession(accessToken: string | undefined) {
  vi.mocked(createClient).mockReturnValue({
    auth: {
      getSession: vi.fn().mockResolvedValue({
        data: { session: accessToken ? { access_token: accessToken } : null },
        error: null,
      }),
    },
  } as never);
}

function mockFetch(response: Response) {
  const fetchMock = vi.fn().mockResolvedValue(response);
  vi.stubGlobal("fetch", fetchMock);
  return fetchMock;
}

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function htmlResponse(status: number) {
  return new Response("<html><body>error page</body></html>", {
    status,
    headers: { "Content-Type": "text/html" },
  });
}

type Result = { data: unknown; status: number };

// 実際の fetch と同様に、signal が中断されたら reason で reject する fetch のモック
function abortableFetch() {
  return vi.fn(
    (_url: string, init: RequestInit) =>
      new Promise((_resolve, reject) => {
        const signal = init.signal as AbortSignal;
        if (signal.aborted) {
          reject(signal.reason);
          return;
        }
        signal.addEventListener("abort", () => reject(signal.reason));
      }),
  );
}

describe("customFetch", () => {
  beforeEach(() => {
    vi.stubEnv("NEXT_PUBLIC_API_URL", API_URL);
    mockSession("test-access-token");
  });

  afterEach(() => {
    vi.unstubAllEnvs();
    vi.unstubAllGlobals();
    vi.clearAllMocks();
  });

  it("成功したJSONの応答を data・status・headers で返し、Bearer を付ける", async () => {
    const fetchMock = mockFetch(jsonResponse({ status: "ok" }));

    const res = await customFetch<Result>(`${API_URL}/health`, {
      method: "GET",
    });

    expect(res.status).toBe(200);
    expect(res.data).toEqual({ status: "ok" });
    const [, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(new Headers(init.headers).get("Authorization")).toBe(
      "Bearer test-access-token",
    );
  });

  it("セッションがなければ Authorization を付けずに送る", async () => {
    mockSession(undefined);
    const fetchMock = mockFetch(jsonResponse({ status: "ok" }));

    await customFetch(`${API_URL}/health`, { method: "GET" });

    const [, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(new Headers(init.headers).has("Authorization")).toBe(false);
  });

  it("セッションの取得に失敗しても、Authorization を付けずに送る", async () => {
    vi.mocked(createClient).mockReturnValue({
      auth: {
        getSession: vi.fn().mockRejectedValue(new Error("session broken")),
      },
    } as never);
    const fetchMock = mockFetch(jsonResponse({ status: "ok" }));

    const res = await customFetch<Result>(`${API_URL}/health`, {
      method: "GET",
    });

    expect(res.status).toBe(200);
    const [, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(new Headers(init.headers).has("Authorization")).toBe(false);
  });

  it("API 以外のホスト（署名付き URL など）には Bearer を付けない", async () => {
    const getSession = vi.fn().mockResolvedValue({
      data: { session: { access_token: "test-access-token" } },
      error: null,
    });
    vi.mocked(createClient).mockReturnValue({ auth: { getSession } } as never);
    const fetchMock = mockFetch(jsonResponse({ ok: true }));

    await customFetch(`https://storage.test/upload/x`, {
      method: "PUT",
    });

    const [, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(new Headers(init.headers).has("Authorization")).toBe(false);
    expect(getSession).not.toHaveBeenCalled();
  });

  it("生成された getHealth も customFetch を通り、Bearer を付ける", async () => {
    const fetchMock = mockFetch(jsonResponse({ status: "ok" }));

    const res = await getHealth();

    expect(res.status).toBe(200);
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe(`${API_URL}/health`);
    expect(new Headers(init.headers).get("Authorization")).toBe(
      "Bearer test-access-token",
    );
  });

  it("APIエラーは code だけを残し、detail と errors を返さない", async () => {
    mockFetch(
      jsonResponse(
        {
          type: "about:blank",
          title: "Unprocessable Entity",
          status: 422,
          detail: "drop is out of range",
          code: "out_of_range",
          errors: [{ message: "lat must be between", location: "body.lat" }],
        },
        422,
      ),
    );

    const res = await customFetch<Result>(`${API_URL}/v1/drops`, {
      method: "POST",
    });

    expect(res.status).toBe(422);
    expect(res.data).toEqual({ code: "out_of_range" });
  });

  it("JSON の code が文字列でなければ、HTTP ステータスからの code にする", async () => {
    mockFetch(jsonResponse({ code: 422, detail: "x" }, 500));

    const res = await customFetch<Result>(`${API_URL}/v1/me`, {
      method: "GET",
    });

    expect(res.data).toEqual({ code: "internal_error" });
  });

  it.each([204, 205, 304])(
    "本文のない %i は data を undefined にして返す",
    async (status) => {
      mockFetch(new Response(null, { status }));

      const res = await customFetch<Result>(`${API_URL}/v1/me`, {
        method: "POST",
      });

      expect(res.status).toBe(status);
      expect(res.data).toBeUndefined();
    },
  );

  it("本文が空の 200 は型どおりでないので ApiClientError にする", async () => {
    mockFetch(new Response("", { status: 200 }));

    const error = await customFetch(`${API_URL}/v1/me`, {
      method: "GET",
    }).catch((e: unknown) => e);

    expect(error).toBeInstanceOf(ApiClientError);
    expect((error as ApiClientError).code).toBe("internal_error");
    expect((error as ApiClientError).status).toBe(200);
  });

  it("Supabase の設定が欠けていれば、fetch せずに internal_error にする", async () => {
    // 実際の createClient（env.ts の検査を含む）を使い、URL を空にする
    const actual =
      await vi.importActual<typeof import("../supabase/client")>(
        "../supabase/client",
      );
    vi.mocked(createClient).mockImplementation(actual.createClient);
    vi.stubEnv("NEXT_PUBLIC_SUPABASE_URL", "");
    const fetchMock = mockFetch(jsonResponse({ status: "ok" }));

    const error = await customFetch(`${API_URL}/health`, {
      method: "GET",
    }).catch((e: unknown) => e);

    expect(error).toBeInstanceOf(ApiClientError);
    expect((error as ApiClientError).code).toBe("internal_error");
    expect((error as ApiClientError).message).not.toContain("NEXT_PUBLIC");
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("呼び出し側が signal を渡さなければ、既定のタイムアウトを付ける", async () => {
    const fetchMock = mockFetch(jsonResponse({ status: "ok" }));

    await customFetch(`${API_URL}/health`, { method: "GET" });

    const [, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(init.signal).toBeInstanceOf(AbortSignal);
    expect(init.signal?.aborted).toBe(false);
  });

  it("呼び出し側が signal を渡しても、既定のタイムアウトと併用する", async () => {
    const fetchMock = mockFetch(jsonResponse({ status: "ok" }));
    const controller = new AbortController();

    await customFetch(`${API_URL}/health`, {
      method: "GET",
      signal: controller.signal,
    });

    const [, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(init.signal).toBeInstanceOf(AbortSignal);
    expect(init.signal?.aborted).toBe(false);
    controller.abort();
    expect(init.signal?.aborted).toBe(true);
  });

  it("呼び出し側が中断したら、AbortError をそのまま投げる（画面に通信エラーを出さない）", async () => {
    // 実際の fetch と同様に、signal が中断されたら reason で reject する
    vi.stubGlobal(
      "fetch",
      vi.fn(
        (_url: string, init: RequestInit) =>
          new Promise((_resolve, reject) => {
            const signal = init.signal as AbortSignal;
            if (signal.aborted) {
              reject(signal.reason);
              return;
            }
            signal.addEventListener("abort", () => reject(signal.reason));
          }),
      ),
    );
    const controller = new AbortController();

    const pending = customFetch(`${API_URL}/v1/drops`, {
      method: "POST",
      signal: controller.signal,
    }).catch((e: unknown) => e);
    controller.abort();
    const error = await pending;

    expect((error as Error).name).toBe("AbortError");
    expect(error).not.toBeInstanceOf(ApiClientError);
  });

  it("呼び出し側が reason を指定して中断したら、その reason をそのまま投げる", async () => {
    vi.stubGlobal("fetch", abortableFetch());
    const controller = new AbortController();

    const pending = customFetch(`${API_URL}/v1/drops`, {
      method: "POST",
      signal: controller.signal,
    }).catch((e: unknown) => e);
    controller.abort("user-left");

    expect(await pending).toBe("user-left");
  });

  it("既定のタイムアウトは 15 秒で付く", async () => {
    const spy = vi.spyOn(AbortSignal, "timeout");
    mockFetch(jsonResponse({ status: "ok" }));

    await customFetch(`${API_URL}/health`, { method: "GET" });

    expect(spy).toHaveBeenCalledWith(15_000);
    spy.mockRestore();
  });

  it("タイムアウトしたら、fetch が中断され network_error の ApiClientError にする", async () => {
    const timeoutController = new AbortController();
    const spy = vi
      .spyOn(AbortSignal, "timeout")
      .mockReturnValue(timeoutController.signal);
    const fetchMock = abortableFetch();
    vi.stubGlobal("fetch", fetchMock);
    // トークンの取得の後、fetch が始まってから時間切れになる
    setTimeout(
      () =>
        timeoutController.abort(new DOMException("timed out", "TimeoutError")),
      0,
    );

    const error = await customFetch(`${API_URL}/health`, {
      method: "GET",
    }).catch((e: unknown) => e);

    expect(error).toBeInstanceOf(ApiClientError);
    expect((error as ApiClientError).code).toBe("network_error");
    expect(fetchMock).toHaveBeenCalledOnce();
    spy.mockRestore();
  });

  it("トークンの取得が止まっても、タイムアウトで network_error にし、fetch は呼ばない", async () => {
    vi.mocked(createClient).mockReturnValue({
      auth: { getSession: vi.fn(() => new Promise(() => undefined)) },
    } as never);
    const timeoutController = new AbortController();
    const spy = vi
      .spyOn(AbortSignal, "timeout")
      .mockReturnValue(timeoutController.signal);
    const fetchMock = mockFetch(jsonResponse({ status: "ok" }));
    setTimeout(
      () =>
        timeoutController.abort(new DOMException("timed out", "TimeoutError")),
      0,
    );

    const error = await customFetch(`${API_URL}/health`, {
      method: "GET",
    }).catch((e: unknown) => e);

    expect(error).toBeInstanceOf(ApiClientError);
    expect((error as ApiClientError).code).toBe("network_error");
    expect(fetchMock).not.toHaveBeenCalled();
    spy.mockRestore();
  });

  it("トークンの取得が止まっていても、呼び出し側が中断すると AbortError を投げる", async () => {
    vi.mocked(createClient).mockReturnValue({
      auth: { getSession: vi.fn(() => new Promise(() => undefined)) },
    } as never);
    const fetchMock = mockFetch(jsonResponse({ status: "ok" }));
    const controller = new AbortController();

    const pending = customFetch(`${API_URL}/health`, {
      method: "GET",
      signal: controller.signal,
    }).catch((e: unknown) => e);
    setTimeout(() => controller.abort(), 0);

    const error = await pending;
    expect((error as Error).name).toBe("AbortError");
    expect(error).not.toBeInstanceOf(ApiClientError);
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("method・body・呼び出し側の headers をそのまま送り、Authorization を加える", async () => {
    const fetchMock = mockFetch(jsonResponse({ ok: true }));

    await customFetch(`${API_URL}/v1/drops`, {
      method: "POST",
      body: JSON.stringify({ text: "hello" }),
      headers: { "Content-Type": "application/json" },
    });

    const [, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(init.method).toBe("POST");
    expect(init.body).toBe('{"text":"hello"}');
    const headers = new Headers(init.headers);
    expect(headers.get("Content-Type")).toBe("application/json");
    expect(headers.get("Authorization")).toBe("Bearer test-access-token");
  });

  it.each([502, 503])(
    "HTML の %i は JSON として読まず、internal_error として返す",
    async (status) => {
      mockFetch(htmlResponse(status));

      const res = await customFetch<Result>(`${API_URL}/v1/me`, {
        method: "GET",
      });

      expect(res.status).toBe(status);
      expect(res.data).toEqual({ code: "internal_error" });
    },
  );

  it("HTML の 401 は unauthorized として返す（ログインへの誘導に使う）", async () => {
    mockFetch(htmlResponse(401));

    const res = await customFetch<Result>(`${API_URL}/v1/me`, {
      method: "GET",
    });

    expect(res.status).toBe(401);
    expect(res.data).toEqual({ code: "unauthorized" });
  });

  it("空の 502 も internal_error として返す", async () => {
    mockFetch(new Response("", { status: 502 }));

    const res = await customFetch<Result>(`${API_URL}/v1/me`, {
      method: "GET",
    });

    expect(res.data).toEqual({ code: "internal_error" });
  });

  it("HTML の 429 は rate_limited として返す", async () => {
    mockFetch(htmlResponse(429));

    const res = await customFetch<Result>(`${API_URL}/v1/drops`, {
      method: "POST",
    });

    expect(res.status).toBe(429);
    expect(res.data).toEqual({ code: "rate_limited" });
  });

  it("HTML の 4xx は code を付けずに返す（画面は共通の文言を使う）", async () => {
    mockFetch(htmlResponse(404));

    const res = await customFetch<Result>(`${API_URL}/v1/drops/x`, {
      method: "GET",
    });

    expect(res.status).toBe(404);
    expect((res.data as { code?: string }).code).toBeUndefined();
  });

  it("成功したのに JSON でない応答は、本文を含めずに ApiClientError にする", async () => {
    mockFetch(htmlResponse(200));

    const error = await customFetch(`${API_URL}/health`, {
      method: "GET",
    }).catch((e: unknown) => e);

    expect(error).toBeInstanceOf(ApiClientError);
    expect((error as ApiClientError).code).toBe("internal_error");
    expect((error as ApiClientError).status).toBe(200);
    expect((error as ApiClientError).message).not.toContain("error page");
  });

  it("成功した応答が null なら、型どおりでないので ApiClientError にする", async () => {
    mockFetch(jsonResponse(null, 200));

    const error = await customFetch(`${API_URL}/health`, {
      method: "GET",
    }).catch((e: unknown) => e);

    expect(error).toBeInstanceOf(ApiClientError);
    expect((error as ApiClientError).code).toBe("internal_error");
  });

  it("通信そのものが失敗したら network_error の ApiClientError にし、元の例外を出さない", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockRejectedValue(new TypeError("connect ECONNREFUSED 10.0.0.1")),
    );

    const error = await customFetch(`${API_URL}/health`, {
      method: "GET",
    }).catch((e: unknown) => e);

    expect(error).toBeInstanceOf(ApiClientError);
    expect((error as ApiClientError).code).toBe("network_error");
    expect((error as ApiClientError).status).toBeUndefined();
    expect((error as ApiClientError).message).not.toContain("ECONNREFUSED");
  });

  it("本文の読み取りに失敗したら network_error の ApiClientError にする", async () => {
    mockFetch({
      ok: true,
      status: 200,
      headers: new Headers(),
      text: () => Promise.reject(new Error("stream aborted")),
    } as unknown as Response);

    const error = await customFetch(`${API_URL}/health`, {
      method: "GET",
    }).catch((e: unknown) => e);

    expect(error).toBeInstanceOf(ApiClientError);
    expect((error as ApiClientError).code).toBe("network_error");
    expect((error as ApiClientError).message).not.toContain("stream aborted");
  });
});

describe("生成関数のURL", () => {
  const original = process.env.NEXT_PUBLIC_API_URL;

  afterEach(() => {
    vi.unstubAllEnvs();
    if (original === undefined) {
      delete process.env.NEXT_PUBLIC_API_URL;
    } else {
      process.env.NEXT_PUBLIC_API_URL = original;
    }
  });

  it("NEXT_PUBLIC_API_URL が未設定なら開発用の既定値を使う", () => {
    delete process.env.NEXT_PUBLIC_API_URL;

    expect(getGetHealthUrl()).toBe("http://localhost:8080/health");
  });

  it("NEXT_PUBLIC_API_URL が設定されていれば、その値を使う", () => {
    vi.stubEnv("NEXT_PUBLIC_API_URL", API_URL);

    expect(getGetHealthUrl()).toBe(`${API_URL}/health`);
  });
});

describe("getErrorMessage", () => {
  const fallback = getErrorMessage(undefined);

  it.each([
    ["invalid_request", "入力内容を確認してください"],
    ["unauthorized", "ログインし直してください"],
    ["guidelines_required", "ガイドラインへの同意が必要です"],
    ["nickname_required", "ニックネームを設定すると投稿できます"],
    ["suspended", "この操作はできません"],
    ["forbidden", "この操作はできません"],
    ["not_found", "このDropは空気に溶けました"],
    ["tank_not_full", "タンクが満タンになると送れます"],
    ["already_reported", "このDropはもう通報しています"],
    ["low_accuracy", "位置がはっきりしません。窓際か屋外で試してください"],
    ["out_of_campus", "相模原キャンパスの中で使えます"],
    ["out_of_range", "近くに行くと送れます／近くに行くと拾えます"],
    [
      "position_rejected",
      "位置がはっきりしません。少し待ってから試してください",
    ],
    ["rate_limited", "少し待ってから試してください"],
    ["internal_error", "少し待ってから試してください"],
    ["network_error", "通信できませんでした。少し待ってから試してください"],
  ])("%s は固定文言を返す", (code, message) => {
    expect(getErrorMessage(code)).toBe(message);
  });

  it("未知の code や code がないときは、共通の文言を返す", () => {
    expect(getErrorMessage(undefined)).toBe(fallback);
    expect(getErrorMessage("constructor")).toBe(fallback);
    expect(getErrorMessage("unknown_code")).toBe(fallback);
  });
});
