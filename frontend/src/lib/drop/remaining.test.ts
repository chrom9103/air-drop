import { describe, expect, it } from "vitest";
import { remainingLabel } from "./remaining";

const NOW = Date.parse("2026-01-01T00:00:00Z");
const MIN = 60 * 1000;
const HOUR = 60 * MIN;
const DAY = 24 * HOUR;

describe("remainingLabel", () => {
  it.each([
    [2 * DAY + 5 * HOUR + 30 * MIN, "残り 2日 5時間"],
    [2 * DAY + 30 * MIN, "残り 2日"],
    [DAY, "残り 1日"],
    [5 * HOUR + 12 * MIN + 59 * 1000, "残り 5時間 12分"],
    [5 * HOUR, "残り 5時間"],
    [12 * MIN, "残り 12分"],
    [MIN, "残り 1分"],
    [59 * 1000, "まもなく溶けます"],
  ])("残り %d ミリ秒は「%s」", (ms, label) => {
    expect(remainingLabel(NOW + ms, NOW)).toBe(label);
  });

  it("期限を過ぎていれば null", () => {
    expect(remainingLabel(NOW, NOW)).toBeNull();
    expect(remainingLabel(NOW - 1, NOW)).toBeNull();
  });
});
