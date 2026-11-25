import { describe, expect, it } from "vitest";
import {
  bearingDeg,
  compass8,
  distanceLabel,
  distanceM,
  isWithinCatchRange,
} from "./geo";

// 座標はダミー値（赤道付近）だけを使う。緯度 0.001 度はおよそ 111m。
const origin = { lat: 0, lng: 0 };

describe("distanceM", () => {
  it("同じ点なら 0", () => {
    expect(distanceM(origin, origin)).toBe(0);
  });

  it("緯度 0.001 度はおよそ 111m", () => {
    expect(distanceM(origin, { lat: 0.001, lng: 0 })).toBeCloseTo(111.2, 0);
  });

  it("向きを入れ替えても同じ", () => {
    const p = { lat: 0.0003, lng: 0.0004 };
    expect(distanceM(origin, p)).toBeCloseTo(distanceM(p, origin), 6);
  });
});

describe("bearingDeg", () => {
  it.each([
    [{ lat: 0.001, lng: 0 }, 0],
    [{ lat: 0, lng: 0.001 }, 90],
    [{ lat: -0.001, lng: 0 }, 180],
    [{ lat: 0, lng: -0.001 }, 270],
  ])("%j への方位は %d 度", (to, deg) => {
    expect(bearingDeg(origin, to)).toBeCloseTo(deg, 3);
  });

  it("北東はおよそ 45 度", () => {
    expect(bearingDeg(origin, { lat: 0.001, lng: 0.001 })).toBeCloseTo(45, 1);
  });
});

describe("compass8", () => {
  it.each([
    [0, "北"],
    [22.4, "北"],
    [22.6, "北東"],
    [90, "東"],
    [180, "南"],
    [247.5, "西"],
    [337.6, "北"],
    [359.9, "北"],
    [-45, "北西"],
  ])("%d 度は %s", (deg, label) => {
    expect(compass8(deg)).toBe(label);
  });
});

describe("distanceLabel", () => {
  it.each([
    [0, "約 10m"],
    [4, "約 10m"],
    [44, "約 40m"],
    [96, "約 100m"],
    [124, "約 100m"],
    [126, "約 150m"],
    [980, "1km 以上"],
    [1500, "1km 以上"],
  ])("%d m は「%s」", (m, label) => {
    expect(distanceLabel(m)).toBe(label);
  });
});

describe("isWithinCatchRange", () => {
  it("距離が 25m ＋ 誤差以内なら拾える範囲", () => {
    expect(isWithinCatchRange(35, 10)).toBe(true);
    expect(isWithinCatchRange(35.1, 10)).toBe(false);
  });
});
