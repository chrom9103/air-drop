import { beforeEach, describe, expect, it } from "vitest";
import { agreeToGuidelines, getMe, resetMeStub, updateNickname } from "./stub";

describe("API-01 のスタブ", () => {
  beforeEach(() => {
    resetMeStub();
  });

  it("最初は未同意・ニックネーム未設定", async () => {
    const r = await getMe();
    expect(r.ok && r.me.guidelines_agreed).toBe(false);
    expect(r.ok && r.me.nickname).toBe(null);
  });

  it("同意の前はニックネームを設定できない（403 guidelines_required）", async () => {
    await expect(updateNickname("あおぞら")).resolves.toEqual({
      ok: false,
      status: 403,
      code: "guidelines_required",
    });
  });

  it("同意のあとにニックネームを設定できる（前後の空白は除く）", async () => {
    await agreeToGuidelines();
    const r = await updateNickname("  あおぞら ");
    expect(r.ok && r.me.nickname).toBe("あおぞら");
    expect(r.ok && r.me.guidelines_agreed).toBe(true);
  });

  it("範囲外のニックネームは 400 invalid_request", async () => {
    await agreeToGuidelines();
    await expect(updateNickname("   ")).resolves.toEqual({
      ok: false,
      status: 400,
      code: "invalid_request",
    });
  });
});
