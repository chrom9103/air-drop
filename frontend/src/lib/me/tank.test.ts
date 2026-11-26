import { describe, expect, it, vi } from "vitest";
import { createTankStore, TANK_REFILL_MS, tankLevel } from "./tank";

const NOW = Date.parse("2026-01-01T00:00:00Z");
const MIN = 60 * 1000;

function notFull(msUntilReady: number) {
  return { ready: false, ready_at: new Date(NOW + msUntilReady).toISOString() };
}

describe("tankLevel", () => {
  it("満タン（ready_at が null）なら 1", () => {
    expect(tankLevel({ ready: true, ready_at: null }, NOW)).toBe(1);
  });

  it.each([
    [TANK_REFILL_MS, 0],
    [45 * MIN, 0.25],
    [30 * MIN, 0.5],
    [15 * MIN, 0.75],
    [1, 1 - 1 / TANK_REFILL_MS],
  ])("満タンまで %d ミリ秒なら %d", (ms, level) => {
    expect(tankLevel(notFull(ms), NOW)).toBeCloseTo(level, 10);
  });

  it("満タンの時刻を過ぎていれば 1（端末の時計で満タンとみなす）", () => {
    expect(tankLevel(notFull(0), NOW)).toBe(1);
    expect(tankLevel(notFull(-MIN), NOW)).toBe(1);
  });

  it("満タンまで 1 時間より長くても 0 より下げない（端末の時計が遅れているとき）", () => {
    expect(tankLevel(notFull(TANK_REFILL_MS + MIN), NOW)).toBe(0);
  });

  it("ready が true なら ready_at に関係なく 1", () => {
    expect(tankLevel({ ...notFull(30 * MIN), ready: true }, NOW)).toBe(1);
  });

  it("ready_at を読めなければ 0", () => {
    expect(tankLevel({ ready: false, ready_at: "not-a-date" }, NOW)).toBe(0);
  });
});

describe("createTankStore", () => {
  it("はじめは null", () => {
    expect(createTankStore().getSnapshot()).toBeNull();
  });

  it("set で入れ、購読者に知らせる", () => {
    const store = createTankStore();
    const listener = vi.fn();
    store.subscribe(listener);
    const tank = notFull(30 * MIN);
    store.set(tank);
    expect(store.getSnapshot()).toBe(tank);
    expect(listener).toHaveBeenCalledTimes(1);
  });

  it("同じ内容なら前のオブジェクトのまま、知らせない", () => {
    const store = createTankStore();
    const first = notFull(30 * MIN);
    store.set(first);
    const listener = vi.fn();
    store.subscribe(listener);
    store.set({ ...first });
    expect(store.getSnapshot()).toBe(first);
    expect(listener).not.toHaveBeenCalled();
  });

  it("印をつけてから set がなければ、setIfUnchanged で入れる", () => {
    const store = createTankStore();
    const mark = store.mark();
    const tank = { ready: true, ready_at: null };
    store.setIfUnchanged(tank, mark);
    expect(store.getSnapshot()).toBe(tank);
  });

  it("印をつけた後に set されていれば、setIfUnchanged では上書きしない（古い GET の応答）", () => {
    const store = createTankStore();
    const mark = store.mark();
    const sent = notFull(TANK_REFILL_MS);
    store.set(sent);
    store.setIfUnchanged({ ready: true, ready_at: null }, mark);
    expect(store.getSnapshot()).toBe(sent);
  });

  it("clear で null に戻し、購読をやめたら知らせない", () => {
    const store = createTankStore();
    const listener = vi.fn();
    const unsubscribe = store.subscribe(listener);
    store.set({ ready: true, ready_at: null });
    store.clear();
    expect(store.getSnapshot()).toBeNull();
    expect(listener).toHaveBeenCalledTimes(2);
    unsubscribe();
    store.set({ ready: true, ready_at: null });
    expect(listener).toHaveBeenCalledTimes(2);
  });
});
