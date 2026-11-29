import { describe, expect, it } from "vitest";
import {
  closeInSearch,
  isDropId,
  openInSearch,
  parseOverlay,
  planClose,
  sameOverlay,
} from "./query";

// ID はダミー値だけを使う。
const ID = "00000000-0000-4000-8000-000000000001";
const ID2 = "00000000-0000-4000-8000-000000000002";

describe("parseOverlay", () => {
  it("何もなければすべて閉じている", () => {
    expect(parseOverlay("")).toEqual({
      sheet: null,
      dropId: null,
      confirm: null,
    });
  });

  it("3 つの層を読む", () => {
    expect(parseOverlay(`?sheet=mine&drop=${ID}&confirm=delete`)).toEqual({
      sheet: "mine",
      dropId: ID,
      confirm: "delete",
    });
  });

  it("知らない値や uuid でない ID は無視する", () => {
    expect(parseOverlay("?sheet=foo&drop=abc&confirm=bar")).toEqual({
      sheet: null,
      dropId: null,
      confirm: null,
    });
  });

  it("C1 のプレビューと、置く前の確かめを読む", () => {
    expect(parseOverlay("?sheet=post-preview&confirm=place")).toEqual({
      sheet: "post-preview",
      dropId: null,
      confirm: "place",
    });
  });

  it("設定（D3）と、その上のモーダルを読む", () => {
    expect(parseOverlay("?sheet=settings&confirm=nickname")).toEqual({
      sheet: "settings",
      dropId: null,
      confirm: "nickname",
    });
    expect(parseOverlay("?sheet=settings&confirm=delete-account")).toEqual({
      sheet: "settings",
      dropId: null,
      confirm: "delete-account",
    });
    expect(parseOverlay(`?drop=${ID}&confirm=report`)).toEqual({
      sheet: null,
      dropId: ID,
      confirm: "report",
    });
  });

  it("ID の大文字は小文字にそろえる", () => {
    expect(parseOverlay(`?drop=${ID.toUpperCase()}`).dropId).toBe(ID);
  });
});

describe("openInSearch", () => {
  it("ほかのクエリを残して層を足す", () => {
    expect(openInSearch("?x=1", { layer: "sheet", value: "mine" })).toBe(
      "?x=1&sheet=mine",
    );
  });

  it("シートの上に Drop を重ねる", () => {
    expect(openInSearch("?sheet=mine", { layer: "drop", value: ID })).toBe(
      `?sheet=mine&drop=${ID}`,
    );
  });

  it("開いた層より上は閉じる", () => {
    expect(
      openInSearch(`?sheet=mine&drop=${ID}&confirm=delete`, {
        layer: "sheet",
        value: "picked",
      }),
    ).toBe("?sheet=picked");
    expect(
      openInSearch(`?drop=${ID}&confirm=delete`, { layer: "drop", value: ID2 }),
    ).toBe(`?drop=${ID2}`);
  });

  it("Drop の ID は小文字にそろえる", () => {
    expect(openInSearch("", { layer: "drop", value: ID.toUpperCase() })).toBe(
      `?drop=${ID}`,
    );
  });
});

describe("isDropId", () => {
  it("uuid だけを受け付ける", () => {
    expect(isDropId(ID)).toBe(true);
    expect(isDropId(ID.toUpperCase())).toBe(true);
    expect(isDropId("abc")).toBe(false);
    expect(isDropId("")).toBe(false);
  });
});

describe("sameOverlay", () => {
  it("Drop の ID の大文字・小文字を区別しない", () => {
    expect(sameOverlay(`?drop=${ID.toUpperCase()}`, `?drop=${ID}`)).toBe(true);
  });

  it("開いている層が違えば別の画面", () => {
    expect(sameOverlay("?sheet=mine", "?sheet=picked")).toBe(false);
    expect(sameOverlay("?sheet=mine", `?sheet=mine&drop=${ID}`)).toBe(false);
  });
});

describe("closeInSearch", () => {
  it("その層より上を閉じ、下の層とほかのクエリは残す", () => {
    expect(
      closeInSearch(`?x=1&sheet=mine&drop=${ID}&confirm=delete`, "drop"),
    ).toBe("?x=1&sheet=mine");
  });

  it("すべて閉じたら空にする", () => {
    expect(closeInSearch("?sheet=mine", "sheet")).toBe("");
  });
});

describe("planClose", () => {
  it("閉じているなら何もしない", () => {
    expect(planClose("?sheet=mine", [""], "drop")).toEqual({ kind: "none" });
  });

  it("下の履歴が 1 つ前なら 1 つ戻る", () => {
    expect(
      planClose(`?sheet=mine&drop=${ID}`, ["", "?sheet=mine"], "drop"),
    ).toEqual({ kind: "back", steps: 1 });
  });

  it("すべて閉じるときは、層が何もない履歴まで戻る", () => {
    expect(
      planClose(
        `?sheet=mine&drop=${ID}&confirm=delete`,
        ["", "?sheet=mine", `?sheet=mine&drop=${ID}`],
        "sheet",
      ),
    ).toEqual({ kind: "back", steps: 3 });
  });

  it("上の層が残る履歴には戻らない", () => {
    // 地図から B4 を開き、そこから D1 を開いた場合、D1 を閉じると B4 にも戻らない。
    expect(planClose("?sheet=mine", ["", `?drop=${ID}`], "sheet")).toEqual({
      kind: "back",
      steps: 2,
    });
  });

  it("下の履歴がない（直接開いた）ときは、戻らずに置き換える", () => {
    expect(planClose(`?sheet=mine&drop=${ID}`, [], "drop")).toEqual({
      kind: "replace",
      steps: 0,
      search: "?sheet=mine",
    });
  });

  it("下の履歴にも層が残る（リロード後に積んだ）ときは、いちばん古い履歴まで戻って置き換える", () => {
    expect(
      planClose(`?sheet=mine&drop=${ID}`, ["?sheet=mine"], "sheet"),
    ).toEqual({ kind: "replace", steps: 1, search: "" });
  });
});
