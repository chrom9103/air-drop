import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiClientError } from "../api/client";
import { agreeGuidelines, getMe, updateMe } from "../api/generated/me/me";
import { agreeToGuidelines, fetchMe, updateNickname } from "./api";

// 生成された関数が投げる例外の扱いを確かめる。fetch を通すと customFetch が ApiClientError に変えるので、
// ここでは生成された関数そのものを差し替える。
vi.mock("../api/generated/me/me", () => ({
  getMe: vi.fn(),
  agreeGuidelines: vi.fn(),
  updateMe: vi.fn(),
}));

describe("API-01 の通信の例外", () => {
  afterEach(() => {
    vi.clearAllMocks();
  });

  it("ApiClientError は、その code の失敗として返す", async () => {
    vi.mocked(getMe).mockRejectedValue(new ApiClientError("internal_error"));

    await expect(fetchMe()).resolves.toEqual({
      ok: false,
      code: "internal_error",
    });
  });

  it("ほかの例外も投げずに、code なしの失敗として返す（同意が通った後に、状態を戻し忘れないため）", async () => {
    vi.mocked(agreeGuidelines).mockRejectedValue(new RangeError("unexpected"));
    vi.mocked(updateMe).mockRejectedValue(new Error("unexpected"));

    await expect(agreeToGuidelines()).resolves.toEqual({
      ok: false,
      code: undefined,
    });
    await expect(updateNickname("あおぞら")).resolves.toEqual({
      ok: false,
      code: undefined,
    });
  });
});
