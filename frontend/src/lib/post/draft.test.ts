import { describe, expect, it, vi } from "vitest";
import { createDraftStore, EMPTY_DRAFT } from "./draft";

// 下書きはダミーの文字列だけを使う。

describe("createDraftStore", () => {
  it("はじめは空", () => {
    expect(createDraftStore().getSnapshot()).toBe(EMPTY_DRAFT);
  });

  it("一部を書き換えると、ほかの欄は残し、購読者に知らせる", () => {
    const store = createDraftStore();
    const listener = vi.fn();
    store.subscribe(listener);
    store.update({ bodyText: "あ" });
    store.update({ handleName: "い" });
    expect(store.getSnapshot()).toEqual({ bodyText: "あ", handleName: "い" });
    expect(listener).toHaveBeenCalledTimes(2);
  });

  it("変わらないあいだは同じオブジェクトを返し、知らせない", () => {
    const store = createDraftStore();
    store.update({ bodyText: "あ" });
    const before = store.getSnapshot();
    const listener = vi.fn();
    store.subscribe(listener);
    store.update({ bodyText: "あ" });
    expect(store.getSnapshot()).toBe(before);
    expect(listener).not.toHaveBeenCalled();
  });

  it("clear で空に戻す", () => {
    const store = createDraftStore();
    store.update({ bodyText: "あ", handleName: "い" });
    store.clear();
    expect(store.getSnapshot()).toBe(EMPTY_DRAFT);
  });

  it("購読をやめたら知らせない", () => {
    const store = createDraftStore();
    const listener = vi.fn();
    const unsubscribe = store.subscribe(listener);
    unsubscribe();
    store.update({ bodyText: "あ" });
    expect(listener).not.toHaveBeenCalled();
  });
});
