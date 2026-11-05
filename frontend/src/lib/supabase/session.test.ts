import { createServerClient } from "@supabase/ssr";
import { NextRequest } from "next/server";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { updateSession } from "./session";

vi.mock("@supabase/ssr", () => ({
  createServerClient: vi.fn(),
}));

describe("updateSession", () => {
  const getClaims = vi.fn();

  beforeEach(() => {
    vi.stubEnv("NEXT_PUBLIC_SUPABASE_URL", "https://example.supabase.co");
    vi.stubEnv("NEXT_PUBLIC_SUPABASE_PUBLISHABLE_KEY", "sb_publishable_test");
    getClaims.mockResolvedValue({ data: null, error: null });
  });

  afterEach(() => {
    vi.unstubAllEnvs();
    vi.clearAllMocks();
  });

  it("更新された Cookie をレスポンスに付け、JWT を検証する", async () => {
    vi.mocked(createServerClient).mockImplementation((_url, _key, options) => {
      options.cookies.setAll?.(
        [
          {
            name: "sb-access-token",
            value: "refreshed",
            options: { path: "/" },
          },
        ],
        {},
      );
      return { auth: { getClaims } } as never;
    });

    const request = new NextRequest("http://localhost:3000/");
    const response = await updateSession(request);

    expect(response.cookies.get("sb-access-token")?.value).toBe("refreshed");
    expect(getClaims).toHaveBeenCalledOnce();
  });

  it("Cookie が更新されなければ、レスポンスに Cookie を付けない", async () => {
    vi.mocked(createServerClient).mockImplementation(() => {
      return { auth: { getClaims } } as never;
    });

    const request = new NextRequest("http://localhost:3000/");
    const response = await updateSession(request);

    expect(response.cookies.getAll()).toEqual([]);
    expect(getClaims).toHaveBeenCalledOnce();
  });
});
