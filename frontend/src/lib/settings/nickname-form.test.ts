import { describe, expect, it } from "vitest";
import {
  checkNicknameField,
  nicknameLength,
  nicknameSaveFailure,
} from "./nickname-form";

describe("nicknameLength", () => {
  it("前後の空白を除き、絵文字を 1 字として数える", () => {
    expect(nicknameLength("  ひなた ")).toBe(3);
    expect(nicknameLength("🌸a")).toBe(2);
    expect(nicknameLength("   ")).toBe(0);
  });
});

describe("checkNicknameField", () => {
  it("1〜16字なら、前後の空白を除いた値を返す", () => {
    expect(checkNicknameField(" ひなた ")).toEqual({
      ok: true,
      value: "ひなた",
    });
    expect(checkNicknameField("あ".repeat(16))).toEqual({
      ok: true,
      value: "あ".repeat(16),
    });
  });

  it("空欄・空白だけは、入れるよう促す", () => {
    expect(checkNicknameField("")).toEqual({
      ok: false,
      message: "ニックネームを入れてください",
    });
    expect(checkNicknameField("   ")).toEqual({
      ok: false,
      message: "ニックネームを入れてください",
    });
  });

  it("17字以上は、多い字数を出す", () => {
    expect(checkNicknameField("あ".repeat(17))).toEqual({
      ok: false,
      message: "1字多いです。16字以内にしてください",
    });
    expect(checkNicknameField("あ".repeat(20))).toEqual({
      ok: false,
      message: "4字多いです。16字以内にしてください",
    });
  });

  it("U+0000 を含むものは止める", () => {
    expect(checkNicknameField("ひな\u0000た")).toEqual({
      ok: false,
      message: "使えない文字が入っています",
    });
  });
});

describe("nicknameSaveFailure", () => {
  it("401 はログインへ戻す", () => {
    expect(nicknameSaveFailure("unauthorized")).toEqual({ kind: "login" });
  });

  it("403 guidelines_required は A4 を出す", () => {
    expect(nicknameSaveFailure("guidelines_required")).toEqual({
      kind: "onboarding",
    });
  });

  it("400 invalid_request は欄の誤りにする", () => {
    expect(nicknameSaveFailure("invalid_request")).toEqual({
      kind: "field",
      message: "1〜16字にしてください",
    });
  });

  it.each(["network_error", "rate_limited", "internal_error", undefined])(
    "%s は、少し待って試すよう促す",
    (code) => {
      expect(nicknameSaveFailure(code)).toEqual({
        kind: "retry",
        message: "保存できませんでした。少し待ってから試してください",
      });
    },
  );
});
