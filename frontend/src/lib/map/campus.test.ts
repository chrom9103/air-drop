import { describe, expect, it } from "vitest";
import {
  boundsOf,
  type CampusBoundary,
  expandBounds,
  outsideMask,
  parseCampusBoundary,
  type Position,
} from "./campus";

// 時計回りの四角形（経度 139.40〜139.41、緯度 35.56〜35.57）。
const CLOCKWISE_SQUARE: Position[] = [
  [139.4, 35.56],
  [139.4, 35.57],
  [139.41, 35.57],
  [139.41, 35.56],
  [139.4, 35.56],
];

const COUNTER_CLOCKWISE_SQUARE: Position[] = [...CLOCKWISE_SQUARE].reverse();

// 符号付き面積の 2 倍。正なら反時計回り。
function signedArea(ring: Position[]): number {
  let sum = 0;
  for (let i = 0; i < ring.length - 1; i++) {
    sum += ring[i][0] * ring[i + 1][1] - ring[i + 1][0] * ring[i][1];
  }
  return sum;
}

describe("parseCampusBoundary", () => {
  it("GeoJSON の MultiPolygon をそのまま受け取る", () => {
    const value = { type: "MultiPolygon", coordinates: [[CLOCKWISE_SQUARE]] };
    expect(parseCampusBoundary(value)).toEqual(value);
  });

  it("Polygon は MultiPolygon にそろえる", () => {
    expect(
      parseCampusBoundary({ type: "Polygon", coordinates: [CLOCKWISE_SQUARE] }),
    ).toEqual({ type: "MultiPolygon", coordinates: [[CLOCKWISE_SQUARE]] });
  });

  it.each([
    ["null", null],
    ["文字列（16 進の EWKB など）", "0106000020E6100000"],
    ["Point", { type: "Point", coordinates: [139.4, 35.56] }],
    ["座標がない", { type: "MultiPolygon" }],
    ["空の MultiPolygon", { type: "MultiPolygon", coordinates: [] }],
    [
      "閉じていない輪",
      { type: "MultiPolygon", coordinates: [[CLOCKWISE_SQUARE.slice(0, 4)]] },
    ],
    [
      "数でない座標",
      {
        type: "MultiPolygon",
        coordinates: [[[["a", 1], ...CLOCKWISE_SQUARE.slice(1)]]],
      },
    ],
  ])("形が違えば null（%s）", (_, value) => {
    expect(parseCampusBoundary(value)).toBeNull();
  });
});

describe("boundsOf", () => {
  it("すべての多角形の外側の輪を囲む", () => {
    const boundary: CampusBoundary = {
      type: "MultiPolygon",
      coordinates: [
        [CLOCKWISE_SQUARE],
        [
          [
            [139.42, 35.55],
            [139.43, 35.55],
            [139.43, 35.555],
            [139.42, 35.55],
          ],
        ],
      ],
    };
    expect(boundsOf(boundary)).toEqual([
      [139.4, 35.55],
      [139.43, 35.57],
    ]);
  });
});

describe("expandBounds", () => {
  it("まわりに指定した距離だけ広げる（緯度 1 度 ≒ 111.32km）", () => {
    const [[west, south], [east, north]] = expandBounds(
      [
        [139.4, 35.56],
        [139.41, 35.57],
      ],
      1000,
    );
    const dLat = 1000 / 111_320;
    expect(south).toBeCloseTo(35.56 - dLat, 10);
    expect(north).toBeCloseTo(35.57 + dLat, 10);
    // 経度の 1 度は、緯度 35.565 度では cos の分だけ短い。
    const dLng = dLat / Math.cos((35.565 * Math.PI) / 180);
    expect(west).toBeCloseTo(139.4 - dLng, 10);
    expect(east).toBeCloseTo(139.41 + dLng, 10);
  });
});

describe("outsideMask", () => {
  it("世界の四角形にキャンパスの穴を開け、外側は反時計回り・穴は時計回りにする", () => {
    for (const ring of [CLOCKWISE_SQUARE, COUNTER_CLOCKWISE_SQUARE]) {
      const mask = outsideMask({
        type: "MultiPolygon",
        coordinates: [[ring]],
      });
      expect(mask.coordinates).toHaveLength(1);
      const [outer, hole] = mask.coordinates[0];
      expect(signedArea(outer)).toBeGreaterThan(0);
      expect(signedArea(hole)).toBeLessThan(0);
      expect(boundsOf({ type: "MultiPolygon", coordinates: [[hole]] })).toEqual(
        [
          [139.4, 35.56],
          [139.41, 35.57],
        ],
      );
    }
  });

  it("キャンパスの中の穴は、幕の島にする", () => {
    const inner: Position[] = [
      [139.403, 35.563],
      [139.404, 35.563],
      [139.404, 35.564],
      [139.403, 35.563],
    ];
    const mask = outsideMask({
      type: "MultiPolygon",
      coordinates: [[CLOCKWISE_SQUARE, inner]],
    });
    expect(mask.coordinates).toHaveLength(2);
    expect(mask.coordinates[1]).toHaveLength(1);
    expect(signedArea(mask.coordinates[1][0])).toBeGreaterThan(0);
  });

  it("元の境界を書き換えない", () => {
    const ring = [...CLOCKWISE_SQUARE];
    outsideMask({ type: "MultiPolygon", coordinates: [[ring]] });
    expect(ring).toEqual(CLOCKWISE_SQUARE);
  });
});
