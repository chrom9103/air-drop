import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createLongPress } from "./long-press";

function setup() {
  const callbacks = {
    onStart: vi.fn(),
    onCancel: vi.fn(),
    onComplete: vi.fn(),
    onAlternative: vi.fn(),
  };
  const press = createLongPress(800, callbacks, {
    set: (callback, ms) => setTimeout(callback, ms),
    clear: (handle) => clearTimeout(handle as ReturnType<typeof setTimeout>),
  });
  return { press, ...callbacks };
}

describe("createLongPress", () => {
  beforeEach(() => {
    vi.useFakeTimers();
  });
  afterEach(() => {
    vi.useRealTimers();
  });

  it("押し続けて満ちたら onComplete を呼び、あとの click は無視する", () => {
    const t = setup();
    t.press.pointerDown();
    expect(t.onStart).toHaveBeenCalledOnce();
    vi.advanceTimersByTime(800);
    expect(t.onComplete).toHaveBeenCalledOnce();
    t.press.pointerUp();
    t.press.click();
    expect(t.onCancel).not.toHaveBeenCalled();
    expect(t.onAlternative).not.toHaveBeenCalled();
  });

  it("満ちる前に離したら取り消し、何も送らない", () => {
    const t = setup();
    t.press.pointerDown();
    vi.advanceTimersByTime(799);
    t.press.pointerUp();
    t.press.click();
    vi.advanceTimersByTime(1000);
    expect(t.onCancel).toHaveBeenCalledOnce();
    expect(t.onComplete).not.toHaveBeenCalled();
    expect(t.onAlternative).not.toHaveBeenCalled();
  });

  it("タッチで離したあと、click より先に pointerleave が来ても、click を無視する", () => {
    const t = setup();
    t.press.pointerDown();
    vi.advanceTimersByTime(800);
    t.press.pointerUp();
    t.press.pointerCancel();
    t.press.click();
    expect(t.onComplete).toHaveBeenCalledOnce();
    expect(t.onAlternative).not.toHaveBeenCalled();
  });

  it("押している途中で指がそれたら取り消す。そのあとのキーボードの click は代わりの道になる", () => {
    const t = setup();
    t.press.pointerDown();
    t.press.pointerCancel();
    vi.advanceTimersByTime(1000);
    expect(t.onCancel).toHaveBeenCalledOnce();
    expect(t.onComplete).not.toHaveBeenCalled();

    t.press.click();
    expect(t.onAlternative).toHaveBeenCalledOnce();
  });

  it("pointerdown を経ない click（キーボード・読み上げ機能）は、代わりの道を呼ぶ", () => {
    const t = setup();
    t.press.click();
    expect(t.onAlternative).toHaveBeenCalledOnce();
    expect(t.onStart).not.toHaveBeenCalled();
  });

  it("reset で押している途中を取り消す", () => {
    const t = setup();
    t.press.pointerDown();
    t.press.reset();
    vi.advanceTimersByTime(1000);
    expect(t.onCancel).toHaveBeenCalledOnce();
    expect(t.onComplete).not.toHaveBeenCalled();
  });

  it("押している途中に、もう一度 pointerdown が来ても、数え直さない", () => {
    const t = setup();
    t.press.pointerDown();
    vi.advanceTimersByTime(400);
    t.press.pointerDown();
    vi.advanceTimersByTime(400);
    expect(t.onStart).toHaveBeenCalledOnce();
    expect(t.onComplete).toHaveBeenCalledOnce();
  });
});
