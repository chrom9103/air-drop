import { describe, expect, it } from "vitest";
import {
  PULL_REFRESH_MAX_PX,
  PULL_REFRESH_RESISTANCE,
  PULL_REFRESH_THRESHOLD_PX,
} from "./config";
import { pullOffset, shouldRefresh } from "./pull-refresh";

describe("pullOffset", () => {
  it("上に動かしたときは下げない", () => {
    expect(pullOffset(0)).toBe(0);
    expect(pullOffset(-40)).toBe(0);
  });

  it("指より遅く下げ、最大の距離で止める", () => {
    expect(pullOffset(40)).toBe(40 * PULL_REFRESH_RESISTANCE);
    expect(pullOffset(10_000)).toBe(PULL_REFRESH_MAX_PX);
  });
});

describe("shouldRefresh", () => {
  it("決めた距離だけ引っぱったら読み直す", () => {
    expect(shouldRefresh(pullOffset(PULL_REFRESH_THRESHOLD_PX))).toBe(true);
    expect(shouldRefresh(pullOffset(PULL_REFRESH_THRESHOLD_PX - 1))).toBe(
      false,
    );
  });
});
