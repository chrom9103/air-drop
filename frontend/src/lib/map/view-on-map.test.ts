import { describe, expect, it } from "vitest";
import { viewOnMapCamera } from "./view-on-map";

// 座標はダミー値だけを使う。
const TO = { lat: 35.5, lng: 139.4 };

describe("viewOnMapCamera", () => {
  it("粒を中心にし、画面の上から 25% の高さに置く", () => {
    expect(viewOnMapCamera(TO, 16, 800, 18, 0.25)).toEqual({
      center: [139.4, 35.5],
      zoom: 18,
      offset: [0, -200],
    });
  });

  it("いまの拡大率のほうが大きければ、そのままにする", () => {
    expect(viewOnMapCamera(TO, 19.5, 800, 18, 0.25).zoom).toBe(19.5);
  });

  it("ずれは px の整数にする", () => {
    expect(viewOnMapCamera(TO, 18, 845, 18, 0.25).offset).toEqual([0, -211]);
  });
});
