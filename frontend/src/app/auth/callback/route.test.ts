import { NextRequest } from "next/server";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { GET } from "./route";
import { createClient } from "@/lib/supabase/server";

vi.mock("@/lib/supabase/server", () => ({
  createClient: vi.fn(),
}));

const exchangeCodeForSession = vi.fn();

function callbackRequest(search: string) {
  return new NextRequest(`http://localhost:3000/auth/callback${search}`);
}

describe("GET /auth/callback", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    vi.mocked(createClient).mockResolvedValue({
      auth: { exchangeCodeForSession },
    } as never);
  });

  it("認証コードをセッションに交換し、/ へ戻す", async () => {
    exchangeCodeForSession.mockResolvedValue({ data: {}, error: null });

    const response = await GET(callbackRequest("?code=test-code"));

    expect(exchangeCodeForSession).toHaveBeenCalledWith("test-code");
    expect(response.status).toBe(307);
    expect(response.headers.get("location")).toBe("http://localhost:3000/");
  });

  it("戻り先は NEXT_PUBLIC_SITE_URL から作り、リクエストの host（0.0.0.0）は使わない", async () => {
    vi.stubEnv("NEXT_PUBLIC_SITE_URL", "http://localhost:3000");
    exchangeCodeForSession.mockResolvedValue({ data: {}, error: null });

    const request = new NextRequest(
      "http://0.0.0.0:3000/auth/callback?code=test-code",
    );
    const response = await GET(request);

    expect(response.headers.get("location")).toBe("http://localhost:3000/");
    vi.unstubAllEnvs();
  });

  it("認証コードがなければ、交換せずに失敗時の戻り先へ戻す", async () => {
    const response = await GET(callbackRequest("?error=access_denied"));

    expect(exchangeCodeForSession).not.toHaveBeenCalled();
    expect(response.headers.get("location")).toBe(
      "http://localhost:3000/?auth=error",
    );
  });

  it("交換に失敗したら、失敗時の戻り先へ戻す", async () => {
    exchangeCodeForSession.mockResolvedValue({
      data: { session: null },
      error: new Error("invalid code"),
    });

    const response = await GET(callbackRequest("?code=bad-code"));

    expect(response.headers.get("location")).toBe(
      "http://localhost:3000/?auth=error",
    );
  });
});
