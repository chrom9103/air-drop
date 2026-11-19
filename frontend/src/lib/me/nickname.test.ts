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

  // サーバーも DB に保存できないため断る（backend/internal/me の normalizeNickname）
  it("U+0000 を含むものは受け付けない", () => {
    expect(checkNickname("あ\u0000お")).toEqual({ ok: false });
    expect(checkNickname("\u0000")).toEqual({ ok: false });
  });

  it("絵文字は1字として数える", () => {
    expect(checkNickname("😀".repeat(16)).ok).toBe(true);
    expect(checkNickname("😀".repeat(17))).toEqual({ ok: false });
  });

  // 除く空白は、サーバー（backend/internal/me の isTrimSpace）と揃える
  it("U+FEFF は除き、U+0085 は除かない（サーバーと同じ）", () => {
    expect(checkNickname("\uFEFFあおぞら\uFEFF")).toEqual({
      ok: true,
      value: "あおぞら",
    });
    expect(checkNickname("あ".repeat(16) + "\uFEFF").ok).toBe(true);
    expect(checkNickname("\u0085")).toEqual({ ok: true, value: "\u0085" });
    expect(checkNickname("\n\u2028\u3000あおぞら\r")).toEqual({
      ok: true,
      value: "あおぞら",
    });
  });
});
