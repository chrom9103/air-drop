import { createServerClient } from "@supabase/ssr";
import { NextRequest } from "next/server";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { isAdminPath, updateSession } from "./session";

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

  describe("/admin", () => {
    const maybeSingle = vi.fn();
    const eq = vi.fn(() => ({ maybeSingle }));
    const select = vi.fn(() => ({ eq }));
    const from = vi.fn(() => ({ select }));

    function mockClient(refreshCookie = false) {
      vi.mocked(createServerClient).mockImplementation(
        (_url, _key, options) => {
          if (refreshCookie) {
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
          }
          return { auth: { getClaims }, from } as never;
        },
      );
    }

    function signedIn() {
      getClaims.mockResolvedValue({
        data: { claims: { sub: "user-1" } },
        error: null,
      });
    }

    it("運営なら、そのまま通す", async () => {
      mockClient();
      signedIn();
      maybeSingle.mockResolvedValue({ data: { role: "admin" }, error: null });

      const response = await updateSession(
        new NextRequest("http://localhost:3000/admin"),
      );

      expect(response.headers.get("location")).toBeNull();
      expect(from).toHaveBeenCalledWith("profiles");
      expect(select).toHaveBeenCalledWith("role");
      expect(eq).toHaveBeenCalledWith("id", "user-1");
    });

    it("運営でなければ、地図（/）へ戻し、更新された Cookie も付ける", async () => {
      mockClient(true);
      signedIn();
      maybeSingle.mockResolvedValue({ data: { role: "user" }, error: null });

      const response = await updateSession(
        new NextRequest("http://localhost:3000/admin/reports"),
      );

      expect(response.status).toBe(307);
      expect(response.headers.get("location")).toBe("http://localhost:3000/");
      expect(response.cookies.get("sb-access-token")?.value).toBe("refreshed");
    });

    it("ログインしていなければ、profiles を読まずに地図へ戻す", async () => {
      mockClient();

      const response = await updateSession(
        new NextRequest("http://localhost:3000/admin"),
      );

      expect(response.headers.get("location")).toBe("http://localhost:3000/");
      expect(from).not.toHaveBeenCalled();
    });

    it("profiles を読めなければ、地図へ戻す", async () => {
      mockClient();
      signedIn();
      maybeSingle.mockResolvedValue({ data: null, error: { code: "500" } });

      const response = await updateSession(
        new NextRequest("http://localhost:3000/admin"),
      );

      expect(response.headers.get("location")).toBe("http://localhost:3000/");
    });

    it("ほかのパスでは profiles を読まない", async () => {
      mockClient();
      signedIn();

      const response = await updateSession(
        new NextRequest("http://localhost:3000/administrator"),
      );

      expect(response.headers.get("location")).toBeNull();
      expect(from).not.toHaveBeenCalled();
    });
  });
});

describe("isAdminPath", () => {
  it("/admin とその下だけを管理画面とする", () => {
    expect(isAdminPath("/admin")).toBe(true);
    expect(isAdminPath("/admin/")).toBe(true);
    expect(isAdminPath("/admin/x")).toBe(true);
    expect(isAdminPath("/administrator")).toBe(false);
    expect(isAdminPath("/")).toBe(false);
  });
});
