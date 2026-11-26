import { describe, expect, it } from "vitest";
import {
  bodyError,
  checkBody,
  checkHandleName,
  countChars,
  handleNameError,
  previewReadiness,
} from "./validate";

// 本文・ハンドルネームはダミーの文字列だけを使う。

describe("countChars", () => {
  it("絵文字や結合しないサロゲートペアを 1 字として数える", () => {
    expect(countChars("あ😀a")).toBe(3);
  });
});

describe("checkBody", () => {
  it.each(["", "   ", "\n\t　"])("空・空白だけ（%j）は本文なし", (raw) => {
    expect(checkBody(raw)).toEqual({ kind: "empty" });
  });

  it("前後の空白と改行は残したまま返す", () => {
    expect(checkBody(" あ\n")).toEqual({ kind: "ok", value: " あ\n" });
  });

  it("140 字ちょうどは通す", () => {
    expect(checkBody("あ".repeat(140)).kind).toBe("ok");
  });

  it("141 字は超えた字数を返す", () => {
    expect(checkBody("あ".repeat(141))).toEqual({ kind: "too_long", over: 1 });
  });

  it("絵文字はコードポイントで数える（UTF-16 で数えると 280 字になる）", () => {
    expect(checkBody("😀".repeat(140)).kind).toBe("ok");
  });

  it("前後の空白も字数に入る（サーバーと同じ）", () => {
    expect(checkBody(`${"あ".repeat(140)} `)).toEqual({
      kind: "too_long",
      over: 1,
    });
  });

  it("U+0000 を含むものは受け付けない", () => {
    expect(checkBody("あ\u0000")).toEqual({ kind: "invalid" });
  });
});

describe("checkHandleName", () => {
  it.each(["", "  ", "　"])(
    "空欄（%j）は空として扱い、エラーにしない",
    (raw) => {
      expect(checkHandleName(raw)).toEqual({ kind: "empty" });
    },
  );

  it("前後の空白を除いて返す", () => {
    expect(checkHandleName("  なまえ ")).toEqual({
      kind: "ok",
      value: "なまえ",
    });
  });

  it("16 字は通し、17 字は超えた字数を返す", () => {
    expect(checkHandleName("あ".repeat(16)).kind).toBe("ok");
    expect(checkHandleName("あ".repeat(17))).toEqual({
      kind: "too_long",
      over: 1,
    });
  });

  it("U+0000 を含むものは受け付けない", () => {
    expect(checkHandleName("あ\u0000")).toEqual({ kind: "invalid" });
  });
});

describe("エラーの文言", () => {
  it("超えた字数を示す", () => {
    expect(bodyError({ kind: "too_long", over: 3 })).toBe(
      "3字多いです。140字以内にしてください",
    );
    expect(handleNameError({ kind: "too_long", over: 1 })).toBe(
      "1字多いです。16字以内にしてください",
    );
  });

  it("空のうちはエラーにしない", () => {
    expect(bodyError({ kind: "empty" })).toBeNull();
    expect(handleNameError({ kind: "empty" })).toBeNull();
  });
});

describe("previewReadiness", () => {
  it("本文があり、ハンドルネームが空欄なら押せる", () => {
    expect(
      previewReadiness({
        bodyText: "あ",
        handleName: "",
        image: null,
        audio: null,
      }),
    ).toEqual({
      ready: true,
    });
  });

  it("本文も写真も音声もなければ、理由を返す", () => {
    expect(
      previewReadiness({
        bodyText: " ",
        handleName: "",
        image: null,
        audio: null,
      }),
    ).toEqual({
      ready: false,
      reason: "テキスト・写真・音声のどれか1つを入れてください",
    });
  });

  it("本文がなくても、音声があれば押せる", () => {
    expect(
      previewReadiness({
        bodyText: "",
        handleName: "",
        image: null,
        audio: {},
      }),
    ).toEqual({
      ready: true,
    });
  });

  it("本文がなくても、写真があれば押せる", () => {
    expect(
      previewReadiness({
        bodyText: " ",
        handleName: "",
        image: {},
        audio: null,
      }),
    ).toEqual({
      ready: true,
    });
  });

  it("写真があっても、本文が上限を超えていれば押せない", () => {
    expect(
      previewReadiness({
        bodyText: "あ".repeat(141),
        handleName: "",
        image: {},
        audio: null,
      }),
    ).toEqual({
      ready: false,
      reason: "赤い欄を直すと、プレビューを見られます",
    });
  });

  it("誤りの欄が 1 つなら、直すよう案内する", () => {
    expect(
      previewReadiness({
        bodyText: "あ",
        handleName: "あ".repeat(17),
        image: null,
        audio: null,
      }),
    ).toEqual({
      ready: false,
      reason: "赤い欄を直すと、プレビューを見られます",
    });
  });

  it("誤りの欄が 2 つなら、数も示す", () => {
    expect(
      previewReadiness({
        bodyText: "あ".repeat(141),
        handleName: "あ".repeat(17),
        image: null,
        audio: null,
      }),
    ).toEqual({
      ready: false,
      reason: "赤い欄を直すと、プレビューを見られます（2か所）",
    });
  });
});
