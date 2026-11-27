import { describe, expect, it, vi } from "vitest";
import type { DropListItem, ListOutcome } from "./list";
import type { DeleteOutcome } from "./mine";
import { createDropListStore, type DropListDeps } from "./list-store";

// 座標・ID・中身はダミー値だけを使う。
const ID_A = "00000000-0000-4000-8000-00000000000a";
const ID_B = "00000000-0000-4000-8000-00000000000b";
const NOW = Date.parse("2026-01-01T00:00:00Z");
const HERE = { lat: 35.5667, lng: 139.4025, accuracyM: 10 };
// 緯度 0.0001 度はおよそ 11m。
const MOVED = { lat: 35.5668, lng: 139.4025, accuracyM: 10 };

function item(id: string): DropListItem {
  return {
    id,
    expires_at: "2026-01-01T03:00:00Z",
    display_name: "なまえ",
    preview: { text: "あ", has_image: false, has_audio: false },
    display_position: { lat: 0, lng: 0 },
    in_range: null,
  };
}

type Pending<T> = { resolve: (value: T) => void; signal?: AbortSignal };

// 通信を手で終わらせられるストアを作る。
function setup() {
  const lists: Pending<ListOutcome>[] = [];
  const deletes: Pending<DeleteOutcome>[] = [];
  const deps = {
    fetchList: vi.fn(
      (_position: unknown, signal: AbortSignal) =>
        new Promise<ListOutcome>((resolve) => lists.push({ resolve, signal })),
    ),
    deleteDrop: vi.fn(
      () => new Promise<DeleteOutcome>((resolve) => deletes.push({ resolve })),
    ),
    now: () => NOW,
    onLoginRequired: vi.fn(),
    onOnboardingRequired: vi.fn(),
    onGone: vi.fn(),
  } satisfies DropListDeps;
  const store = createDropListStore(deps);
  return { store, deps, lists, deletes };
}

// Promise の then を流す。
const flush = () => new Promise((r) => setTimeout(r, 0));

async function loaded(items: DropListItem[] = [item(ID_A), item(ID_B)]) {
  const ctx = setup();
  ctx.store.load(HERE);
  ctx.lists[0].resolve({ ok: true, items });
  await flush();
  return ctx;
}

describe("load", () => {
  it("読めたら一覧と時刻を入れ、読んでいる途中は loading", async () => {
    const { store, deps, lists } = setup();
    const listener = vi.fn();
    store.subscribe(listener);
    store.load(HERE);
    expect(deps.fetchList).toHaveBeenCalledWith(HERE, expect.anything());
    expect(store.getSnapshot().loading).toBe(true);
    lists[0].resolve({ ok: true, items: [item(ID_A)] });
    await flush();
    expect(store.getSnapshot()).toMatchObject({
      items: [item(ID_A)],
      loadedAt: NOW,
      loading: false,
      failed: false,
    });
    expect(listener).toHaveBeenCalled();
  });

  it("読み直しに失敗しても、前の一覧は残して failed にする", async () => {
    const { store, lists } = await loaded();
    store.load(HERE);
    lists[1].resolve({ ok: false, code: "internal_error" });
    await flush();
    expect(store.getSnapshot()).toMatchObject({
      loading: false,
      failed: true,
    });
    expect(store.getSnapshot().items).toHaveLength(2);
  });

  it("401 はログインへ、403 guidelines_required は A4 へ。failed にはしない", async () => {
    const { store, deps, lists } = setup();
    store.load(null);
    lists[0].resolve({ ok: false, code: "unauthorized" });
    await flush();
    expect(deps.onLoginRequired).toHaveBeenCalledTimes(1);
    store.load(null);
    lists[1].resolve({ ok: false, code: "guidelines_required" });
    await flush();
    expect(deps.onOnboardingRequired).toHaveBeenCalledTimes(1);
    expect(store.getSnapshot()).toMatchObject({
      loading: false,
      failed: false,
    });
  });

  it("読み直すと前の通信を中断し、前の結果は当てない", async () => {
    const { store, lists } = setup();
    store.load(null);
    store.load(HERE);
    expect(lists[0].signal?.aborted).toBe(true);
    lists[0].resolve({ ok: true, items: [item(ID_A)] });
    await flush();
    expect(store.getSnapshot().items).toBeNull();
    lists[1].resolve({ ok: true, items: [item(ID_B)] });
    await flush();
    expect(store.getSnapshot().items).toEqual([item(ID_B)]);
  });

  it("stop で中断し、一覧は残す", async () => {
    const { store, lists } = await loaded();
    store.load(HERE);
    store.stop();
    expect(lists[1].signal?.aborted).toBe(true);
    expect(store.getSnapshot()).toMatchObject({ loading: false });
    expect(store.getSnapshot().items).toHaveLength(2);
  });
});

describe("reloadIfMoved", () => {
  it("まだ読んでいなければ何もしない", () => {
    const { store, deps } = setup();
    store.reloadIfMoved(HERE, 10);
    expect(deps.fetchList).not.toHaveBeenCalled();
  });

  it("位置なしで読んだあと、位置が分かったら読み直す", async () => {
    const { store, deps, lists } = setup();
    store.load(null);
    lists[0].resolve({ ok: true, items: [] });
    await flush();
    store.reloadIfMoved(HERE, 10);
    expect(deps.fetchList).toHaveBeenLastCalledWith(HERE, expect.anything());
  });

  it("しきい値より動いていなければ読まず、動いたら読む", async () => {
    const { store, deps } = await loaded();
    store.reloadIfMoved(HERE, 10);
    expect(deps.fetchList).toHaveBeenCalledTimes(1);
    store.reloadIfMoved(MOVED, 10);
    expect(deps.fetchList).toHaveBeenCalledTimes(2);
  });

  it("読んでいる途中は何もしない", () => {
    const { store, deps } = setup();
    store.load(null);
    store.reloadIfMoved(HERE, 10);
    expect(deps.fetchList).toHaveBeenCalledTimes(1);
  });

  it("失敗しても、読もうとした位置と比べるので、同じ位置で読み直しを繰り返さない", async () => {
    const { store, deps, lists } = await loaded();
    store.load(MOVED);
    lists[1].resolve({ ok: false, code: "internal_error" });
    await flush();
    store.reloadIfMoved(MOVED, 10);
    expect(deps.fetchList).toHaveBeenCalledTimes(2);
  });
});

describe("remove", () => {
  it("削除している途中は deleting、できたら行を消す", async () => {
    const { store, deps, deletes } = await loaded();
    const done = store.remove(ID_A);
    expect(deps.deleteDrop).toHaveBeenCalledWith(ID_A);
    expect(store.getSnapshot().rows.get(ID_A)).toEqual({ kind: "deleting" });
    deletes[0].resolve({ ok: true });
    await done;
    expect(store.getSnapshot().items?.map((i) => i.id)).toEqual([ID_B]);
    expect(store.getSnapshot().rows.has(ID_A)).toBe(false);
    expect(deps.onGone).not.toHaveBeenCalled();
  });

  it("削除している途中に、同じ行をもう一度消そうとしても送らない", async () => {
    const { store, deps } = await loaded();
    void store.remove(ID_A);
    void store.remove(ID_A);
    expect(deps.deleteDrop).toHaveBeenCalledTimes(1);
  });

  it("一覧にない行は送らない（もう消した行をもう一度消そうとしたときなど）", async () => {
    const { store, deps, deletes } = await loaded();
    const done = store.remove(ID_A);
    deletes[0].resolve({ ok: true });
    await done;
    await store.remove(ID_A);
    await store.remove("00000000-0000-4000-8000-00000000000c");
    expect(deps.deleteDrop).toHaveBeenCalledTimes(1);
  });

  it("403 forbidden・404 は行を消して知らせる", async () => {
    const { store, deps, deletes } = await loaded();
    const done = store.remove(ID_A);
    deletes[0].resolve({ ok: false, code: "forbidden" });
    await done;
    expect(store.getSnapshot().items?.map((i) => i.id)).toEqual([ID_B]);
    expect(deps.onGone).toHaveBeenCalledWith("このDropは空気に溶けました");
  });

  it("通信・サーバーの失敗は、行を残して文言を出す", async () => {
    const { store, deletes } = await loaded();
    const done = store.remove(ID_A);
    deletes[0].resolve({ ok: false, code: "network_error" });
    await done;
    expect(store.getSnapshot().items).toHaveLength(2);
    expect(store.getSnapshot().rows.get(ID_A)).toEqual({
      kind: "failed",
      message: "削除できませんでした。少し待ってから試してください",
    });
  });

  it("401 は行の状態を戻してログインへ", async () => {
    const { store, deps, deletes } = await loaded();
    const done = store.remove(ID_A);
    deletes[0].resolve({ ok: false, code: "unauthorized" });
    await done;
    expect(deps.onLoginRequired).toHaveBeenCalledTimes(1);
    expect(store.getSnapshot().rows.has(ID_A)).toBe(false);
  });

  it("削除の途中で reset されたら、結果を当てない", async () => {
    const { store, deps, deletes } = await loaded();
    const done = store.remove(ID_A);
    store.reset();
    deletes[0].resolve({ ok: false, code: "forbidden" });
    await done;
    expect(store.getSnapshot().items).toBeNull();
    expect(store.getSnapshot().rows.size).toBe(0);
    expect(deps.onGone).not.toHaveBeenCalled();
  });
});

describe("extend・drop", () => {
  it("extend は寿命を書き換える", async () => {
    const { store } = await loaded();
    store.extend(ID_A, "2026-01-02T00:00:00Z");
    expect(store.getSnapshot().items?.[0].expires_at).toBe(
      "2026-01-02T00:00:00Z",
    );
  });

  it("drop は行を消して知らせる。一覧にない行なら何もしない", async () => {
    const { store, deps } = await loaded();
    store.drop(ID_A, "溶けた");
    expect(store.getSnapshot().items?.map((i) => i.id)).toEqual([ID_B]);
    expect(deps.onGone).toHaveBeenCalledWith("溶けた");
    store.drop(ID_A, "溶けた");
    expect(deps.onGone).toHaveBeenCalledTimes(1);
  });
});

describe("reset", () => {
  it("通信を中断し、一覧を消す", async () => {
    const { store, lists } = await loaded();
    store.load(HERE);
    store.reset();
    expect(lists[1].signal?.aborted).toBe(true);
    expect(store.getSnapshot()).toMatchObject({
      items: null,
      loadedAt: null,
      loading: false,
      failed: false,
    });
  });

  it("reset の後は、まだ読んでいないときと同じく、動いても読み直さない", async () => {
    const { store, deps } = await loaded();
    store.reset();
    store.reloadIfMoved(MOVED, 10);
    expect(deps.fetchList).toHaveBeenCalledTimes(1);
  });
});

describe("削除を渡さないストア（D2）", () => {
  it("remove は何もしない", async () => {
    const lists: ((value: ListOutcome) => void)[] = [];
    const store = createDropListStore({
      fetchList: () => new Promise((resolve) => lists.push(resolve)),
      now: () => NOW,
      onLoginRequired: vi.fn(),
      onOnboardingRequired: vi.fn(),
      onGone: vi.fn(),
    });
    store.load(null);
    lists[0]({ ok: true, items: [item(ID_A)] });
    await flush();
    await store.remove(ID_A);
    expect(store.getSnapshot().items).toHaveLength(1);
    expect(store.getSnapshot().rows.size).toBe(0);
  });
});
