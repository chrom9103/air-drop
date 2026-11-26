import { describe, expect, it, vi } from "vitest";
import {
  createZoomReset,
  RESET_ZOOM_HOLD_MS,
  type ZoomEnv,
} from "./reset-zoom";

const ORIGINAL = "width=device-width, initial-scale=1";
const LOCKED = `${ORIGINAL}, maximum-scale=1`;

function setup(initialScale: number | undefined, withMeta = true) {
  let content = ORIGINAL;
  let scale = initialScale;
  const meta = {
    getAttribute: () => content,
    setAttribute: (_: string, value: string) => {
      content = value;
    },
  };
  const blur = vi.fn();
  let nextId = 0;
  const tasks = new Map<number, { fn: () => void; ms: number }>();
  const env: ZoomEnv = {
    doc: {
      activeElement: { blur },
      querySelector: () => (withMeta ? meta : null),
    } as unknown as ZoomEnv["doc"],
    getScale: () => scale,
    schedule: (fn, ms) => {
      const id = nextId++;
      tasks.set(id, { fn, ms });
      return id;
    },
    cancel: (id) => {
      tasks.delete(id as number);
    },
  };
  // 予約されている処理をすべて走らせる（時間が過ぎたことにする）。
  function runTasks() {
    const all = [...tasks.values()];
    tasks.clear();
    for (const t of all) t.fn();
  }
  return {
    reset: createZoomReset(env),
    blur,
    tasks,
    runTasks,
    content: () => content,
    setScale: (s: number) => {
      scale = s;
    },
  };
}

describe("createZoomReset", () => {
  it("拡大されていれば、一時的に maximum-scale=1 を足し、あとで元に戻す", () => {
    const s = setup(1.5);
    s.reset();
    expect(s.blur).toHaveBeenCalledOnce();
    expect(s.content()).toBe(LOCKED);
    expect([...s.tasks.values()].map((t) => t.ms)).toEqual([
      RESET_ZOOM_HOLD_MS,
    ]);
    s.runTasks();
    expect(s.content()).toBe(ORIGINAL);
  });

  it("戻す前にまた呼ばれても、最初の content に戻し、予約は 1 つだけにする", () => {
    const s = setup(1.5);
    s.reset();
    s.reset();
    expect(s.content()).toBe(LOCKED);
    expect(s.tasks.size).toBe(1);
    s.runTasks();
    expect(s.content()).toBe(ORIGINAL);
  });

  it("戻したあとにまた拡大されたら、もう一度戻せる", () => {
    const s = setup(1.5);
    s.reset();
    s.runTasks();
    s.reset();
    expect(s.content()).toBe(LOCKED);
    s.runTasks();
    expect(s.content()).toBe(ORIGINAL);
  });

  it("戻す前に倍率が 1 になってから呼ばれても、予約した復元はそのまま走る", () => {
    const s = setup(1.5);
    s.reset();
    s.setScale(1);
    s.reset();
    expect(s.tasks.size).toBe(1);
    s.runTasks();
    expect(s.content()).toBe(ORIGINAL);
  });

  it("拡大されていなければ、フォーカスだけ外し、viewport には触れない", () => {
    const s = setup(1);
    s.reset();
    expect(s.blur).toHaveBeenCalledOnce();
    expect(s.content()).toBe(ORIGINAL);
    expect(s.tasks.size).toBe(0);
  });

  it("倍率が取れなければ、viewport には触れない", () => {
    const s = setup(undefined);
    s.reset();
    expect(s.content()).toBe(ORIGINAL);
    expect(s.tasks.size).toBe(0);
  });

  it("viewport の meta がなければ何もしない", () => {
    const s = setup(2, false);
    expect(() => s.reset()).not.toThrow();
    expect(s.tasks.size).toBe(0);
  });
});
