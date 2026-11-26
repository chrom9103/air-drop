import { describe, expect, it, vi } from "vitest";
import { RESET_ZOOM_HOLD_MS, resetPageZoom } from "./reset-zoom";

const ORIGINAL = "width=device-width, initial-scale=1";

function setup(scale: number | undefined, withMeta = true) {
  let content = ORIGINAL;
  const meta = {
    getAttribute: () => content,
    setAttribute: (_: string, value: string) => {
      content = value;
    },
  };
  const blur = vi.fn();
  const tasks: Array<{ fn: () => void; ms: number }> = [];
  const env = {
    doc: {
      activeElement: { blur },
      querySelector: () => (withMeta ? meta : null),
    } as unknown as Pick<Document, "activeElement" | "querySelector">,
    scale,
    schedule: (fn: () => void, ms: number) => tasks.push({ fn, ms }),
  };
  return { env, blur, tasks, content: () => content };
}

describe("resetPageZoom", () => {
  it("拡大されていれば、一時的に maximum-scale=1 を足し、あとで元に戻す", () => {
    const s = setup(1.5);
    resetPageZoom(s.env);
    expect(s.blur).toHaveBeenCalledOnce();
    expect(s.content()).toBe(`${ORIGINAL}, maximum-scale=1`);
    expect(s.tasks).toHaveLength(1);
    expect(s.tasks[0].ms).toBe(RESET_ZOOM_HOLD_MS);
    s.tasks[0].fn();
    expect(s.content()).toBe(ORIGINAL);
  });

  it("拡大されていなければ、フォーカスだけ外し、viewport には触れない", () => {
    const s = setup(1);
    resetPageZoom(s.env);
    expect(s.blur).toHaveBeenCalledOnce();
    expect(s.content()).toBe(ORIGINAL);
    expect(s.tasks).toHaveLength(0);
  });

  it("倍率が取れなければ、viewport には触れない", () => {
    const s = setup(undefined);
    resetPageZoom(s.env);
    expect(s.content()).toBe(ORIGINAL);
    expect(s.tasks).toHaveLength(0);
  });

  it("viewport の meta がなければ何もしない", () => {
    const s = setup(2, false);
    expect(() => resetPageZoom(s.env)).not.toThrow();
    expect(s.tasks).toHaveLength(0);
  });
});
