import { describe, expect, it } from "vitest";
import { markersKey, toMarkerFeatures } from "./marker-features";
import type { VisibleMarker } from "./markers";

// 座標と ID はダミー値だけを使う。
const A = "00000000-0000-4000-8000-00000000000a";
const B = "00000000-0000-4000-8000-00000000000b";

const a: VisibleMarker = {
  id: A,
  lat: 1,
  lng: 2,
  expiresAt: 10_000,
  stage: 1,
};
const b: VisibleMarker = {
  id: B,
  lat: 3,
  lng: 4,
  expiresAt: 20_000,
  stage: 3,
};

describe("toMarkerFeatures", () => {
  it("経度・緯度の順で点にし、段階を持たせる", () => {
    expect(toMarkerFeatures([a]).features[0]).toEqual({
      type: "Feature",
      properties: { id: A, stage: 1, sort: -10 },
      geometry: { type: "Point", coordinates: [2, 1] },
    });
  });

  it("期限が早い粒ほど、重なり順を大きく（上に）する", () => {
    const [fa, fb] = toMarkerFeatures([a, b]).features;
    expect(fa.properties.sort).toBeGreaterThan(fb.properties.sort);
  });
});

describe("markersKey", () => {
  it("並び順が違っても同じ", () => {
    expect(markersKey([a, b])).toBe(markersKey([b, a]));
  });

  it("段階・位置・期限のどれかが変われば変わる", () => {
    const base = markersKey([a]);
    expect(markersKey([{ ...a, stage: 2 }])).not.toBe(base);
    expect(markersKey([{ ...a, lat: 9 }])).not.toBe(base);
    expect(markersKey([{ ...a, expiresAt: 11_000 }])).not.toBe(base);
  });

  it("粒が増えたり減ったりすれば変わる", () => {
    expect(markersKey([a, b])).not.toBe(markersKey([a]));
    expect(markersKey([])).toBe("");
  });
});
