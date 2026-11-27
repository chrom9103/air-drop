import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  type BrowserLike,
  createOverlayNavigator,
  POP_TIMEOUT_MS,
} from "./history";

const ID = "00000000-0000-4000-8000-000000000001";
const ID2 = "00000000-0000-4000-8000-000000000002";

// ブラウザの履歴をまねる。
// 本物と同じく go はすぐには移らず、flush を呼んだときに移って popstate を起こす。
function fakeBrowser(initialSearch = "", initialState: unknown = null) {
  const entries: { state: unknown; search: string }[] = [
    { state: initialState, search: initialSearch },
  ];
  let index = 0;
  const queued: number[] = [];
  let goCalls = 0;
  const listeners = new Set<() => void>();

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
        goCalls += 1;
        queued.push(delta ?? 0);
      },
    },
    onPop: (cb) => {
      listeners.add(cb);
      return () => listeners.delete(cb);
    },
  };

  // 待っている go をすべて移し、そのたびに popstate を起こす。
  // 範囲の外に出る go は、本物と同じく何もしない（popstate も起きない）。
  function flush() {
    while (queued.length > 0) {
      const target = index + (queued.shift() ?? 0);
      if (target < 0 || target >= entries.length) continue;
      index = target;
      sync();
      for (const cb of [...listeners]) cb();
    }
  }

  // 待っている go を捨てる（ブラウザが移らなかったときをまねる）。
  function discard() {
    queued.length = 0;
  }

  // 利用者が戻るボタンを押す。
  function pressBack() {
    browser.history.go(-1);
    flush();
  }

  return {
    browser,
    entries,
    index: () => index,
    location,
    flush,
    discard,
    pressBack,
    listenerCount: () => listeners.size,
    goCalls: () => goCalls,
  };
}

describe("createOverlayNavigator", () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it("開くと履歴を積み、閉じると戻る", () => {
    const fake = fakeBrowser();
    const nav = createOverlayNavigator(fake.browser);

    nav.open({ layer: "sheet", value: "mine" });
    nav.open({ layer: "drop", value: ID });
    expect(fake.location.search).toBe(`?sheet=mine&drop=${ID}`);
    expect(fake.entries).toHaveLength(3);

    nav.close("drop");
    fake.flush();
    expect(fake.location.search).toBe("?sheet=mine");
    expect(fake.index()).toBe(1);

    nav.close("sheet");
    fake.flush();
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
    fake.flush();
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

  it("Drop の ID の大文字・小文字が違うだけなら、履歴を積まない", () => {
    const fake = fakeBrowser(`?drop=${ID.toUpperCase()}`);
    const nav = createOverlayNavigator(fake.browser);
    nav.open({ layer: "drop", value: ID });
    expect(fake.entries).toHaveLength(1);

    nav.open({ layer: "drop", value: ID2.toUpperCase() });
    expect(fake.location.search).toBe(`?drop=${ID2}`);
  });

  it("uuid でない Drop の ID では、履歴を積まない", () => {
    const fake = fakeBrowser();
    const nav = createOverlayNavigator(fake.browser);
    nav.open({ layer: "drop", value: "abc" });
    expect(fake.entries).toHaveLength(1);
    expect(fake.location.search).toBe("");
  });

  it("戻り終わる前にもう一度閉じても、二重に戻らない（アプリの外に出ない）", () => {
    const fake = fakeBrowser();
    const nav = createOverlayNavigator(fake.browser);
    nav.open({ layer: "sheet", value: "mine" });

    nav.close("sheet");
    nav.close("sheet");
    // 2 回目も戻ると、アプリより前の履歴に出てしまう。
    expect(fake.goCalls()).toBe(1);
    fake.flush();
    expect(fake.index()).toBe(0);
    expect(fake.location.search).toBe("");

    // 戻り終われば、また開閉できる。
    nav.open({ layer: "sheet", value: "picked" });
    expect(fake.location.search).toBe("?sheet=picked");
  });

  it("戻り終わる前の開く操作は受け付けない", () => {
    const fake = fakeBrowser();
    const nav = createOverlayNavigator(fake.browser);
    nav.open({ layer: "sheet", value: "mine" });

    nav.close("sheet");
    nav.open({ layer: "drop", value: ID });
    fake.flush();
    expect(fake.entries).toHaveLength(2);
    expect(fake.location.search).toBe("");
  });

  it("戻り終えたら popstate の待ち受けを外す", () => {
    const fake = fakeBrowser();
    const nav = createOverlayNavigator(fake.browser);
    nav.open({ layer: "sheet", value: "mine" });
    nav.close("sheet");
    expect(fake.listenerCount()).toBe(1);
    fake.flush();
    expect(fake.listenerCount()).toBe(0);
  });

  it("popstate が来なければ待つのをやめ、あとの戻る操作で置き換えない", () => {
    const fake = fakeBrowser("?sheet=mine");
    const nav = createOverlayNavigator(fake.browser);
    nav.open({ layer: "drop", value: ID });

    // 戻れなかったことにする（go を捨てる）。
    nav.close("sheet");
    fake.discard();
    vi.advanceTimersByTime(POP_TIMEOUT_MS);
    expect(fake.listenerCount()).toBe(0);

    // 開閉をまた受け付ける。
    nav.open({ layer: "confirm", value: "delete" });
    expect(fake.location.search).toBe(`?sheet=mine&drop=${ID}&confirm=delete`);

    // 利用者が戻っても、待っていた置き換えは走らない。
    fake.pressBack();
    expect(fake.location.search).toBe(`?sheet=mine&drop=${ID}`);
  });

  it("21 回以上開き直しても、閉じると地図まで戻る", () => {
    const fake = fakeBrowser();
    const nav = createOverlayNavigator(fake.browser);
    for (let i = 0; i < 25; i++) {
      const id = `00000000-0000-4000-8000-${String(i).padStart(12, "0")}`;
      nav.open({ layer: "drop", value: id });
    }
    expect(fake.entries).toHaveLength(26);

    nav.close("drop");
    fake.flush();
    expect(fake.index()).toBe(0);
    expect(fake.location.search).toBe("");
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
    fake.flush();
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

describe("returnTo", () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it("すぐ下の履歴がその画面なら、1 つ戻る（履歴を増やさない）", () => {
    const fake = fakeBrowser();
    const nav = createOverlayNavigator(fake.browser);
    nav.open({ layer: "sheet", value: "post" });
    nav.open({ layer: "sheet", value: "post-preview" });

    nav.returnTo({ layer: "sheet", value: "post" });
    fake.flush();
    expect(fake.location.search).toBe("?sheet=post");
    expect(fake.index()).toBe(1);

    // そのあと閉じると地図に戻る。
    nav.close("sheet");
    fake.flush();
    expect(fake.location.search).toBe("");
    expect(fake.index()).toBe(0);
  });

  it("直接開いたときは、戻らずにいまの履歴を置き換える（アプリの外に出ない）", () => {
    const fake = fakeBrowser("?sheet=post-preview");
    const nav = createOverlayNavigator(fake.browser);

    nav.returnTo({ layer: "sheet", value: "post" });
    expect(fake.goCalls()).toBe(0);
    expect(fake.entries).toHaveLength(1);
    expect(fake.location.search).toBe("?sheet=post");

    nav.close("sheet");
    expect(fake.location.search).toBe("");
  });

  it("すでにその画面なら何もしない", () => {
    const fake = fakeBrowser();
    const nav = createOverlayNavigator(fake.browser);
    nav.open({ layer: "sheet", value: "post" });

    nav.returnTo({ layer: "sheet", value: "post" });
    expect(fake.goCalls()).toBe(0);
    expect(fake.entries).toHaveLength(2);
  });

  it("戻り終わる前は受け付けない", () => {
    const fake = fakeBrowser();
    const nav = createOverlayNavigator(fake.browser);
    nav.open({ layer: "sheet", value: "post" });
    nav.open({ layer: "sheet", value: "post-preview" });

    nav.returnTo({ layer: "sheet", value: "post" });
    nav.returnTo({ layer: "sheet", value: "post" });
    expect(fake.goCalls()).toBe(1);
  });
});

describe("closeThenOpen", () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it("シートを閉じて戻り終えてから Drop を開く。戻るボタンで地図に戻る", () => {
    const fake = fakeBrowser();
    const nav = createOverlayNavigator(fake.browser);
    nav.open({ layer: "sheet", value: "picked" });

    nav.closeThenOpen("sheet", { layer: "drop", value: ID });
    // 戻り終える前は、まだ開かない。
    expect(fake.location.search).toBe("?sheet=picked");
    fake.flush();
    expect(fake.location.search).toBe(`?drop=${ID}`);
    expect(fake.entries).toHaveLength(2);

    fake.pressBack();
    expect(fake.location.search).toBe("");
    expect(fake.index()).toBe(0);
  });

  it("直接開いたシートは、戻らずに置き換えてから Drop を開く（アプリの外に出ない）", () => {
    const fake = fakeBrowser("?sheet=picked");
    const nav = createOverlayNavigator(fake.browser);

    nav.closeThenOpen("sheet", { layer: "drop", value: ID });
    expect(fake.location.search).toBe(`?drop=${ID}`);
    expect(fake.goCalls()).toBe(0);

    nav.close("drop");
    fake.flush();
    expect(fake.location.search).toBe("");
    expect(fake.index()).toBe(0);
  });

  it("シートが開いていなければ、そのまま開く", () => {
    const fake = fakeBrowser();
    const nav = createOverlayNavigator(fake.browser);
    nav.closeThenOpen("sheet", { layer: "drop", value: ID });
    expect(fake.location.search).toBe(`?drop=${ID}`);
  });

  it("戻れなかったとき（popstate が来ない）は開かない", () => {
    const fake = fakeBrowser();
    const nav = createOverlayNavigator(fake.browser);
    nav.open({ layer: "sheet", value: "picked" });

    nav.closeThenOpen("sheet", { layer: "drop", value: ID });
    fake.discard();
    vi.advanceTimersByTime(POP_TIMEOUT_MS);
    expect(fake.location.search).toBe("?sheet=picked");
  });
});

describe("dismissInPlace", () => {
  it("戻らずにいまの履歴からモーダルを取り除き、下の履歴の記録は残す", () => {
    const fake = fakeBrowser();
    const nav = createOverlayNavigator(fake.browser);
    nav.open({ layer: "sheet", value: "mine" });
    nav.open({ layer: "confirm", value: "delete" });

    nav.dismissInPlace("confirm");
    expect(fake.index()).toBe(2);
    expect(fake.entries).toHaveLength(3);
    expect(fake.entries[2]).toEqual({
      state: { airdropOverlay: { previous: ["", "?sheet=mine"] } },
      search: "?sheet=mine",
    });
  });

  it("モーダルが開いていなければ何もしない", () => {
    const fake = fakeBrowser("?sheet=mine", { __NA: true });
    const nav = createOverlayNavigator(fake.browser);
    nav.dismissInPlace("confirm");
    expect(fake.entries[0]).toEqual({
      state: { __NA: true },
      search: "?sheet=mine",
    });
  });
});
