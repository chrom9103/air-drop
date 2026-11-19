import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { signInWithDiscord, signOutLocally } from "./auth";
import { createClient } from "./client";

vi.mock("./client", () => ({
  createClient: vi.fn(),
}));

describe("signInWithDiscord", () => {
  const signInWithOAuth = vi.fn();

  beforeEach(() => {
    vi.stubEnv("NEXT_PUBLIC_SITE_URL", "http://localhost:3000");
    signInWithOAuth.mockResolvedValue({ data: {}, error: null });
    vi.mocked(createClient).mockReturnValue({
      auth: { signInWithOAuth },
    } as never);
  });

  afterEach(() => {
    vi.unstubAllEnvs();
    vi.clearAllMocks();
  });

  it("Discord を指定し、戻り先に /auth/callback を渡す", async () => {
    const error = await signInWithDiscord();

    expect(signInWithOAuth).toHaveBeenCalledWith({
      provider: "discord",
      options: { redirectTo: "http://localhost:3000/auth/callback" },
    });
    expect(error).toBeNull();
  });

  it("NEXT_PUBLIC_SITE_URL が未設定なら、例外を投げる", async () => {
    vi.stubEnv("NEXT_PUBLIC_SITE_URL", "");

    await expect(signInWithDiscord()).rejects.toThrowError(
      "NEXT_PUBLIC_SITE_URL を設定してください",
    );
    expect(signInWithOAuth).not.toHaveBeenCalled();
  });
});

describe("signOutLocally", () => {
  const signOut = vi.fn();

  beforeEach(() => {
    vi.mocked(createClient).mockReturnValue({
      auth: { signOut },
    } as never);
  });

  afterEach(() => {
    vi.clearAllMocks();
  });

  it("この端末のセッションだけを消す（scope: local）", async () => {
    signOut.mockResolvedValue({ error: null });

    await signOutLocally();

    expect(signOut).toHaveBeenCalledWith({ scope: "local" });
  });

  it("消すのに失敗しても、例外を投げない", async () => {
    signOut.mockRejectedValue(new Error("failed"));

    await expect(signOutLocally()).resolves.toBeUndefined();
  });
});
