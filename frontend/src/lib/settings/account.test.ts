import { describe, expect, it } from "vitest";
import { deleteConfirmed, deleteConfirmWord, deleteOutcome } from "./account";

describe("deleteConfirmWord", () => {
  it("いまのニックネームを返す", () => {
    expect(deleteConfirmWord("ひなた")).toBe("ひなた");
  });

  it("ニックネームがなければ「削除」を返す", () => {
    expect(deleteConfirmWord(null)).toBe("削除");
  });
});

describe("deleteConfirmed", () => {
  it("前後の空白を除いて同じなら押せる", () => {
    expect(deleteConfirmed("ひなた", "ひなた")).toBe(true);
    expect(deleteConfirmed("  ひなた ", "ひなた")).toBe(true);
  });

  it("違えば押せない", () => {
    expect(deleteConfirmed("", "ひなた")).toBe(false);
    expect(deleteConfirmed("ひな", "ひなた")).toBe(false);
    expect(deleteConfirmed("ひ な た", "ひなた")).toBe(false);
  });

  it("ニックネームがなければ「削除」で押せる", () => {
    expect(deleteConfirmed("削除", null)).toBe(true);
    expect(deleteConfirmed("", null)).toBe(false);
  });
});

describe("deleteOutcome", () => {
  it("204 は消えたものとして扱う", () => {
    expect(deleteOutcome({ ok: true })).toEqual({ kind: "deleted" });
  });

  it("404 not_found も消えたものとして扱う", () => {
    expect(deleteOutcome({ ok: false, code: "not_found" })).toEqual({
      kind: "deleted",
    });
  });

  it("401 はログインへ戻す", () => {
    expect(deleteOutcome({ ok: false, code: "unauthorized" })).toEqual({
      kind: "login",
    });
  });

  it.each(["network_error", "rate_limited", "internal_error", undefined])(
    "%s は、少し待って試すよう促す",
    (code) => {
      expect(deleteOutcome({ ok: false, code })).toEqual({
        kind: "retry",
        message: "削除できませんでした。少し待ってから試してください",
      });
    },
  );
});
