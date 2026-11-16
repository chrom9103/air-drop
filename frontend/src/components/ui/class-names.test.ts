import { describe, expect, it } from "vitest";
import { buttonClassName, joinClassNames } from "./class-names";

describe("buttonClassName", () => {
  it("主ボタンは primary で塗り、高さ 48px", () => {
    const c = buttonClassName("primary");
    expect(c).toContain("bg-primary");
    expect(c).toContain("h-12");
    expect(c).toContain("text-white");
  });

  it("削除ボタンはエラーの赤で塗る", () => {
    expect(buttonClassName("danger")).toContain("bg-error");
  });

  it("副ボタンは白に線", () => {
    const c = buttonClassName("secondary");
    expect(c).toContain("bg-white");
    expect(c).toContain("border-line");
  });

  it("文字だけのボタンは高さ 44px で補助の文字色", () => {
    const c = buttonClassName("text");
    expect(c).toContain("h-11");
    expect(c).toContain("text-ink-sub");
  });

  it("どの種類も、押せないときは不透明度 40% にして影を消す", () => {
    for (const v of [
      "primary",
      "danger",
      "secondary",
      "text",
      "discord",
    ] as const) {
      const c = buttonClassName(v);
      expect(c).toContain("disabled:opacity-40");
      expect(c).toContain("disabled:shadow-none");
    }
  });

  it("Discord のボタンは Discord の青で塗り、高さ 56px", () => {
    const c = buttonClassName("discord");
    expect(c).toContain("bg-discord");
    expect(c).toContain("hover:bg-discord-hover");
    expect(c).toContain("h-14");
    expect(c).toContain("text-white");
  });

  it("呼び出し側のクラスを後ろに足す", () => {
    expect(buttonClassName("primary", "w-full").endsWith(" w-full")).toBe(true);
  });
});

describe("joinClassNames", () => {
  it("空の値を飛ばしてつなぐ", () => {
    expect(joinClassNames("a", false, undefined, null, "", "b")).toBe("a b");
  });
});
