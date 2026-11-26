import { afterEach, describe, expect, it, vi } from "vitest";
import { createDraftStore, EMPTY_DRAFT } from "./draft";
import type { DraftAudio } from "./audio";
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
      audio: null,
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

  describe("音声", () => {
    afterEach(() => {
      vi.restoreAllMocks();
    });

    function fakeAudio(url: string): DraftAudio {
      return {
        blob: new Blob([], { type: "audio/webm" }),
        contentType: "audio/webm",
        durationMs: 1000,
        url,
      };
    }

    it("差し替えたとき・外したとき・clear したときに、前の音声の URL を解放する", () => {
      const revoke = vi
        .spyOn(URL, "revokeObjectURL")
        .mockImplementation(() => undefined);
      const store = createDraftStore();
      store.update({ audio: fakeAudio("blob:a") });
      store.update({ audio: fakeAudio("blob:b") });
      store.update({ audio: null });
      store.update({ audio: fakeAudio("blob:c") });
      store.clear();
      expect(revoke.mock.calls).toEqual([["blob:a"], ["blob:b"], ["blob:c"]]);
    });

    it("写真を書き換えても、音声の URL は解放しない", () => {
      const revoke = vi
        .spyOn(URL, "revokeObjectURL")
        .mockImplementation(() => undefined);
      const store = createDraftStore();
      const audio = fakeAudio("blob:a");
      store.update({ audio });
      store.update({ image: null, bodyText: "あ" });
      expect(store.getSnapshot().audio).toBe(audio);
      expect(revoke).not.toHaveBeenCalled();
    });

    it("録音を始めてから clear されていたら、音声を入れずに URL を解放する", () => {
      const revoke = vi
        .spyOn(URL, "revokeObjectURL")
        .mockImplementation(() => undefined);
      const store = createDraftStore();
      const since = store.getGeneration();
      store.clear();
      expect(store.updateSince(since, { audio: fakeAudio("blob:a") })).toBe(
        false,
      );
      expect(store.getSnapshot()).toBe(EMPTY_DRAFT);
      expect(revoke).toHaveBeenCalledWith("blob:a");
    });

    it("clear されていなければ、音声を入れ、ほかの欄は残す", () => {
      const store = createDraftStore();
      store.update({ bodyText: "あ" });
      const since = store.getGeneration();
      const audio = fakeAudio("blob:a");
      expect(store.updateSince(since, { audio })).toBe(true);
      expect(store.getSnapshot()).toMatchObject({ bodyText: "あ", audio });
    });
  });

  describe("消した回数（世代）", () => {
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

    it("clear するたびに進み、下書きが空のままでも購読者に知らせる", () => {
      const store = createDraftStore();
      const listener = vi.fn();
      store.subscribe(listener);
      expect(store.getGeneration()).toBe(0);
      store.clear();
      store.clear();
      expect(store.getGeneration()).toBe(2);
      expect(listener).toHaveBeenCalledTimes(2);
    });

    it("書き換えでは進まない", () => {
      const store = createDraftStore();
      store.update({ bodyText: "あ" });
      store.update({ image: null });
      expect(store.getGeneration()).toBe(0);
    });

    it("始めてから clear されていなければ、写真を入れる", () => {
      const store = createDraftStore();
      const since = store.getGeneration();
      const image = fakeImage("blob:a");
      expect(store.updateSince(since, { image })).toBe(true);
      expect(store.getSnapshot().image).toBe(image);
    });

    it("始めてから clear されていたら（401 でログインへ戻すときなど）、写真を入れずに URL を解放する", () => {
      const revoke = vi
        .spyOn(URL, "revokeObjectURL")
        .mockImplementation(() => undefined);
      const store = createDraftStore();
      const since = store.getGeneration();
      store.clear();
      expect(store.updateSince(since, { image: fakeImage("blob:a") })).toBe(
        false,
      );
      expect(store.getSnapshot()).toBe(EMPTY_DRAFT);
      expect(revoke).toHaveBeenCalledWith("blob:a");
    });

    it("clear されていたら、読み込めなかった結果（null）も入れない", () => {
      const store = createDraftStore();
      const since = store.getGeneration();
      store.clear();
      expect(store.updateSince(since, { image: null })).toBe(false);
      expect(store.getSnapshot()).toBe(EMPTY_DRAFT);
    });
  });
});
