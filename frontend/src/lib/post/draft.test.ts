import { afterEach, describe, expect, it, vi } from "vitest";
import { createDraftStore, EMPTY_DRAFT } from "./draft";
import type { DraftImage } from "./image";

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
    expect(store.getSnapshot()).toEqual({
      bodyText: "あ",
      handleName: "い",
      image: null,
    });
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

  describe("写真", () => {
    afterEach(() => {
      vi.restoreAllMocks();
    });

    function fakeImage(url: string): DraftImage {
      return {
        blob: new Blob([], { type: "image/webp" }),
        contentType: "image/webp",
        url,
      };
    }

    it("差し替えたら、前の写真の URL を解放する", () => {
      const revoke = vi
        .spyOn(URL, "revokeObjectURL")
        .mockImplementation(() => undefined);
      const store = createDraftStore();
      store.update({ image: fakeImage("blob:a") });
      store.update({ image: fakeImage("blob:b") });
      expect(revoke).toHaveBeenCalledTimes(1);
      expect(revoke).toHaveBeenCalledWith("blob:a");
    });

    it("外したとき・clear したときも解放する", () => {
      const revoke = vi
        .spyOn(URL, "revokeObjectURL")
        .mockImplementation(() => undefined);
      const store = createDraftStore();
      store.update({ image: fakeImage("blob:a") });
      store.update({ image: null });
      store.update({ image: fakeImage("blob:b") });
      store.clear();
      expect(revoke.mock.calls).toEqual([["blob:a"], ["blob:b"]]);
    });

    it("ほかの欄を書き換えても、写真の URL は解放しない", () => {
      const revoke = vi
        .spyOn(URL, "revokeObjectURL")
        .mockImplementation(() => undefined);
      const store = createDraftStore();
      const image = fakeImage("blob:a");
      store.update({ image });
      store.update({ bodyText: "あ" });
      expect(store.getSnapshot().image).toBe(image);
      expect(revoke).not.toHaveBeenCalled();
    });
  });
});
