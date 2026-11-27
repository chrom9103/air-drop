import { afterEach, describe, expect, it, vi } from "vitest";
import { createClient } from "../supabase/client";
import { discordName, readDiscordName } from "./discord";

vi.mock("../supabase/client", () => ({
  createClient: vi.fn(),
}));

describe("discordName", () => {
  it("表示名（custom_claims.global_name）を優先する", () => {
    expect(
      discordName({
        full_name: "user_name",
        custom_claims: { global_name: "表示名" },
      }),
    ).toBe("表示名");
  });

  it("表示名がなければ、ユーザー名（full_name）を返す", () => {
    expect(discordName({ full_name: "user_name" })).toBe("user_name");
    expect(discordName({ full_name: "user_name", custom_claims: {} })).toBe(
      "user_name",
    );
    expect(
      discordName({
        full_name: "user_name",
        custom_claims: { global_name: "  " },
      }),
    ).toBe("user_name");
  });

  it("どちらもなければ null を返す", () => {
    expect(discordName({})).toBeNull();
    expect(discordName({ full_name: "" })).toBeNull();
    expect(discordName({ full_name: 1 })).toBeNull();
    expect(discordName(undefined)).toBeNull();
    expect(discordName(null)).toBeNull();
  });

  it("前後の空白を除く", () => {
    expect(discordName({ full_name: " user_name " })).toBe("user_name");
  });
});

describe("readDiscordName", () => {
  afterEach(() => {
    vi.clearAllMocks();
  });

  it("セッションの user_metadata から名前を読む", async () => {
    vi.mocked(createClient).mockReturnValue({
      auth: {
        getClaims: vi.fn().mockResolvedValue({
          data: { claims: { user_metadata: { full_name: "user_name" } } },
          error: null,
        }),
      },
    } as never);

    await expect(readDiscordName()).resolves.toBe("user_name");
  });

  it("セッションがなければ null を返す", async () => {
    vi.mocked(createClient).mockReturnValue({
      auth: {
        getClaims: vi.fn().mockResolvedValue({ data: null, error: null }),
      },
    } as never);

    await expect(readDiscordName()).resolves.toBeNull();
  });

  it("例外は投げずに null を返す", async () => {
    vi.mocked(createClient).mockReturnValue({
      auth: { getClaims: vi.fn().mockRejectedValue(new Error("x")) },
    } as never);

    await expect(readDiscordName()).resolves.toBeNull();
  });
});
