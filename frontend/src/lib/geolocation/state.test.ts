import { describe, expect, it } from "vitest";
import {
  type GeolocationState,
  isGeolocationSupported,
  toErrorState,
  toPermission,
  toReadyState,
} from "./state";

// 座標はダミー値だけを使う。
const position = {
  lat: 0,
  lng: 0,
  accuracyM: 10,
  timestamp: 1000,
  heading: null,
};
const ready: GeolocationState = { status: "ready", position };

describe("toReadyState", () => {
  it("座標・誤差・時刻を詰め替える", () => {
    expect(
      toReadyState({
        coords: { latitude: 0, longitude: 0, accuracy: 10, heading: null },
        timestamp: 1000,
      }),
    ).toEqual({ status: "ready", position });
  });

  it.each([
    [90, 90],
    [0, 0],
    [360, 360],
    [null, null],
    [Number.NaN, null],
    [-1, null],
    [361, null],
  ])("heading %s を %s にする", (heading, expected) => {
    const state = toReadyState({
      coords: { latitude: 0, longitude: 0, accuracy: 10, heading },
      timestamp: 1000,
    });
    expect(state).toEqual({
      status: "ready",
      position: { ...position, heading: expected },
    });
  });
});

describe("toErrorState", () => {
  it.each([
    [1, "denied"],
    [2, "unavailable"],
    [3, "timeout"],
    [99, "unavailable"],
  ])("code %i を %s にする", (code, reason) => {
    expect(toErrorState({ code }, { status: "locating" })).toEqual({
      status: "error",
      reason,
    });
  });

  it("denied 以外では、直前の位置を lastPosition に残す", () => {
    expect(toErrorState({ code: 3 }, ready)).toEqual({
      status: "error",
      reason: "timeout",
      lastPosition: position,
    });
  });

  it("エラーが続いても lastPosition を引き継ぐ", () => {
    const prev = toErrorState({ code: 3 }, ready);
    expect(toErrorState({ code: 2 }, prev)).toEqual({
      status: "error",
      reason: "unavailable",
      lastPosition: position,
    });
  });

  it("denied では直前の位置を残さない", () => {
    expect(toErrorState({ code: 1 }, ready)).toEqual({
      status: "error",
      reason: "denied",
    });
  });
});

describe("toPermission", () => {
  it.each([
    ["granted", "granted"],
    ["denied", "denied"],
    ["prompt", "prompt"],
    ["other", "unknown"],
  ])("%s を %s にする", (state, expected) => {
    expect(toPermission(state)).toBe(expected);
  });
});

describe("isGeolocationSupported", () => {
  it("API がなければ false", () => {
    expect(isGeolocationSupported({ isSecureContext: true })).toBe(false);
  });

  it("HTTPS でなければ false", () => {
    expect(
      isGeolocationSupported({ isSecureContext: false, geolocation: {} }),
    ).toBe(false);
  });

  it("HTTPS で API があれば true", () => {
    expect(
      isGeolocationSupported({ isSecureContext: true, geolocation: {} }),
    ).toBe(true);
  });
});
