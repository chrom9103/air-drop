import { afterEach, describe, expect, it, vi } from "vitest";
import { agreeToGuidelines, updateNickname } from "./api";
import { submitOnboarding } from "./onboarding";

vi.mock("./api", () => ({
  agreeToGuidelines: vi.fn(),
  updateNickname: vi.fn(),
}));

const me = {
  role: "user" as const,
  nickname: "あおぞら",
  guidelines_agreed: true,
  suspended: false,
  o2: { ready: true, ready_at: null },
};

describe("submitOnboarding", () => {
  afterEach(() => {
    vi.clearAllMocks();
  });

  it("未同意なら、同意を送ってからニックネームを送る", async () => {
    vi.mocked(agreeToGuidelines).mockResolvedValue({ ok: true, me });
    vi.mocked(updateNickname).mockResolvedValue({ ok: true, me });

    await expect(submitOnboarding(false, "あおぞら")).resolves.toEqual({
      agreed: true,
      result: { ok: true, me },
    });
    expect(agreeToGuidelines).toHaveBeenCalledTimes(1);
    expect(updateNickname).toHaveBeenCalledWith("あおぞら");
  });

  it("同意済みなら、同意を送らない", async () => {
    vi.mocked(updateNickname).mockResolvedValue({ ok: true, me });

    await submitOnboarding(true, "あおぞら");

    expect(agreeToGuidelines).not.toHaveBeenCalled();
    expect(updateNickname).toHaveBeenCalledTimes(1);
  });

  it("同意に失敗したら、ニックネームを送らず、未同意のまま返す", async () => {
    const failure = { ok: false as const, status: 500, code: "internal_error" };
    vi.mocked(agreeToGuidelines).mockResolvedValue(failure);

    await expect(submitOnboarding(false, "あおぞら")).resolves.toEqual({
      agreed: false,
      result: failure,
    });
    expect(updateNickname).not.toHaveBeenCalled();
  });

  it("同意が通ってニックネームで失敗したら、同意済みとして返す（送り直しで同意を送らない）", async () => {
    const invalid = {
      ok: false as const,
      status: 400,
      code: "invalid_request",
    };
    vi.mocked(agreeToGuidelines).mockResolvedValue({ ok: true, me });
    vi.mocked(updateNickname).mockResolvedValue(invalid);

    const first = await submitOnboarding(false, "あおぞら");
    expect(first).toEqual({ agreed: true, result: invalid });

    // 画面は first.agreed を覚えて送り直す
    await submitOnboarding(first.agreed, "そら");
    expect(agreeToGuidelines).toHaveBeenCalledTimes(1);
    expect(updateNickname).toHaveBeenCalledTimes(2);
  });
});
