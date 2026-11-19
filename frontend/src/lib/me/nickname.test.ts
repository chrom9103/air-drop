import { describe, expect, it } from "vitest";
import { checkNickname } from "./nickname";

describe("checkNickname", () => {
  it("前後の空白を除いて値にする", () => {
    expect(checkNickname("  あおぞら  ")).toEqual({
      ok: true,
      value: "あおぞら",
    });
  });

  it("空や空白だけは受け付けない", () => {
    expect(checkNickname("")).toEqual({ ok: false });
    expect(checkNickname("   ")).toEqual({ ok: false });
  });

  it("16字までは受け付け、17字は受け付けない", () => {
    expect(checkNickname("あ".repeat(16)).ok).toBe(true);
    expect(checkNickname("あ".repeat(17))).toEqual({ ok: false });
  });

  it("U+0000 を含むものは受け付けない", () => {
    expect(checkNickname("あお\u0000ぞら")).toEqual({ ok: false });
  });

  it("絵文字は1字として数える", () => {
    expect(checkNickname("😀".repeat(16)).ok).toBe(true);
    expect(checkNickname("😀".repeat(17))).toEqual({ ok: false });
  });
});
