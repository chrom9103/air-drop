import { describe, expect, it } from "vitest";
import { type BrowserLike, createOverlayNavigator } from "./history";

const ID = "00000000-0000-4000-8000-000000000001";

// ブラウザの履歴をまねる。go は popstate のあとに onceAfterPop の関数を呼ぶ。
function fakeBrowser(initialSearch = "", initialState: unknown = null) {
  const entries: { state: unknown; search: string }[] = [
    { state: initialState, search: initialSearch },
  ];
  let index = 0;
  let afterPop: (() => void) | null = null;

  const location = { pathname: "/", search: initialSearch, hash: "" };
  const sync = () => {
    location.search = entries[index].search;
  };
  const searchOf = (url: string) => url.slice(url.indexOf("/") + 1);

  const browser: BrowserLike = {
    location,
    history: {
      get state() {
        return entries[index].state;
      },
      pushState(state: unknown, _: string, url?: string | URL | null) {
        entries.splice(index + 1);
        entries.push({ state, search: searchOf(String(url)) });
        index += 1;
        sync();
      },
      replaceState(state: unknown, _: string, url?: string | URL | null) {
        entries[index] = { state, search: searchOf(String(url)) };
        sync();
      },
      go(delta?: number) {
        index = Math.max(0, index + (delta ?? 0));
        sync();
        const cb = afterPop;
        afterPop = null;
        cb?.();
      },
    },
    onceAfterPop: (cb) => {
      afterPop = cb;
    },
  };
  return { browser, entries, index: () => index, location };
}

describe("createOverlayNavigator", () => {
  it("開くと履歴を積み、閉じると戻る", () => {
    const fake = fakeBrowser();
    const nav = createOverlayNavigator(fake.browser);

    nav.open({ layer: "sheet", value: "mine" });
    nav.open({ layer: "drop", value: ID });
    expect(fake.location.search).toBe(`?sheet=mine&drop=${ID}`);
    expect(fake.entries).toHaveLength(3);

    nav.close("drop");
    expect(fake.location.search).toBe("?sheet=mine");
    expect(fake.index()).toBe(1);

    nav.close("sheet");
    expect(fake.location.search).toBe("");
    expect(fake.index()).toBe(0);
  });

  it("すべて閉じるときは、まとめて戻る", () => {
    const fake = fakeBrowser();
    const nav = createOverlayNavigator(fake.browser);
    nav.open({ layer: "sheet", value: "mine" });
    nav.open({ layer: "drop", value: ID });
    nav.open({ layer: "confirm", value: "delete" });

    nav.close("sheet");
    expect(fake.location.search).toBe("");
    expect(fake.index()).toBe(0);
  });

  it("同じものを開いても履歴を積まない", () => {
    const fake = fakeBrowser();
    const nav = createOverlayNavigator(fake.browser);
    nav.open({ layer: "sheet", value: "mine" });
    nav.open({ layer: "sheet", value: "mine" });
    expect(fake.entries).toHaveLength(2);
  });

  it("直接開いたときは、戻らずにクエリを置き換える（アプリの外に出ない）", () => {
    const fake = fakeBrowser("?sheet=mine");
    const nav = createOverlayNavigator(fake.browser);
    nav.close("sheet");
    expect(fake.index()).toBe(0);
    expect(fake.entries).toEqual([
      { state: { airdropOverlay: { previous: [] } }, search: "" },
    ]);
  });

  it("直接開いた上に積んだ層は、戻ってから置き換える", () => {
    const fake = fakeBrowser("?sheet=mine");
    const nav = createOverlayNavigator(fake.browser);
    nav.open({ layer: "drop", value: ID });

    nav.close("sheet");
    expect(fake.index()).toBe(0);
    expect(fake.location.search).toBe("");
  });

  it("Next.js の値（__NA）を渡さない（渡すと useSearchParams と連動しない）", () => {
    const fake = fakeBrowser("?confirm=delete", { __NA: true });
    const nav = createOverlayNavigator(fake.browser);
    nav.close("confirm");
    expect(fake.entries[0].state).toEqual({ airdropOverlay: { previous: [] } });

    nav.open({ layer: "sheet", value: "mine" });
    expect(fake.entries[1].state).toEqual({
      airdropOverlay: { previous: [""] },
    });
  });
});
