import { describe, expect, it, vi } from "vitest";
import { createLeaveToLogin } from "./leave";

describe("createLeaveToLogin", () => {
  it("セッションを消し終えるのを待たずに、ログイン画面を出す", () => {
    const show = vi.fn();
    // Auth サーバーが応答しない（終わらない）
    const signOut = vi.fn(() => new Promise<void>(() => {}));

    createLeaveToLogin(show, signOut)();

    expect(signOut).toHaveBeenCalledTimes(1);
    expect(show).toHaveBeenCalledTimes(1);
  });

  it("何度呼ばれても、消すのとログイン画面を出すのは1回だけ", async () => {
    const show = vi.fn();
    const signOut = vi.fn(() => Promise.resolve());
    const leave = createLeaveToLogin(show, signOut);

    leave();
    await Promise.resolve();
    leave();
    leave();

    expect(signOut).toHaveBeenCalledTimes(1);
    expect(show).toHaveBeenCalledTimes(1);
  });
});
