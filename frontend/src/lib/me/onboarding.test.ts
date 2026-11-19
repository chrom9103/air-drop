import { afterEach, describe, expect, it, vi } from "vitest";
import { agreeToGuidelines, updateNickname } from "./api";
import {
  nicknameRejected,
  onboardingFailure,
  submitOnboarding,
} from "./onboarding";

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
    const failure = { ok: false as const, code: "internal_error" };
    vi.mocked(agreeToGuidelines).mockResolvedValue(failure);

    await expect(submitOnboarding(false, "あおぞら")).resolves.toEqual({
      agreed: false,
      result: failure,
    });
    expect(updateNickname).not.toHaveBeenCalled();
  });

  it("同意の後にニックネームで失敗しても、同意済みとして返す（送り直すときに同意を送らない）", async () => {
    const failure = { ok: false as const, code: undefined };
    vi.mocked(agreeToGuidelines).mockResolvedValue({ ok: true, me });
    vi.mocked(updateNickname).mockResolvedValue(failure);

    await expect(submitOnboarding(false, "あおぞら")).resolves.toEqual({
      agreed: true,
      result: failure,
    });
  });
});

describe("onboardingFailure", () => {
  it("401 unauthorized はログインへ戻す", () => {
    expect(onboardingFailure("unauthorized")).toEqual({ kind: "login" });
  });

  it("ほかの code は、その固定文言を出す", () => {
    expect(onboardingFailure("rate_limited")).toEqual({
      kind: "error",
      message: "少し待ってから試してください",
    });
    expect(onboardingFailure("network_error")).toEqual({
      kind: "error",
      message: "通信できませんでした。少し待ってから試してください",
    });
  });

  it("400 invalid_request は、字数の誤りではなく入力の確認の文言にする", () => {
    expect(onboardingFailure("invalid_request")).toEqual({
      kind: "error",
      message: "入力内容を確認してください",
    });
  });

  it("code が分からない失敗は、既定の文言にする", () => {
    expect(onboardingFailure(undefined)).toEqual({
      kind: "error",
      message: "エラーが起きました。少し待ってから試してください",
    });
  });
});

describe("nicknameRejected", () => {
  const invalid = { ok: false as const, code: "invalid_request" };

  it("ニックネームの送信が 400 invalid_request なら true", () => {
    expect(nicknameRejected({ agreed: true, result: invalid })).toBe(true);
  });

  it("同意の送信の失敗は、400 でもニックネームの誤りにしない", () => {
    expect(nicknameRejected({ agreed: false, result: invalid })).toBe(false);
  });

  it("ほかの code の失敗と成功は false", () => {
    expect(
      nicknameRejected({
        agreed: true,
        result: { ok: false, code: "internal_error" },
      }),
    ).toBe(false);
    expect(nicknameRejected({ agreed: true, result: { ok: true, me } })).toBe(
      false,
    );
  });
});
