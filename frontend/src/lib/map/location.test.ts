import { describe, expect, it } from "vitest";
import type { GeoPosition } from "@/lib/geolocation/state";
import type { CampusBoundary, Position } from "./campus";
import {
  circleRing,
  displayedPosition,
  isInsideCampus,
  nextHeading,
} from "./location";

// 座標はダミー値だけを使う。
const position: GeoPosition = {
  lat: 0,
  lng: 0,
  accuracyM: 10,
  timestamp: 1000,
  heading: null,
};

describe("displayedPosition", () => {
  it("ready なら、その位置を出す", () => {
    expect(displayedPosition({ status: "ready", position })).toBe(position);
  });

  it.each(["timeout", "unavailable"] as const)(
    "%s で直前の位置があれば、直前の位置を出す",
    (reason) => {
      expect(
        displayedPosition({ status: "error", reason, lastPosition: position }),
      ).toBe(position);
    },
  );

  it.each([
    ["idle", { status: "idle" } as const],
    ["unsupported", { status: "unsupported" } as const],
    ["locating", { status: "locating" } as const],
    ["denied", { status: "error", reason: "denied" } as const],
    [
      "直前の位置がない timeout",
      { status: "error", reason: "timeout" } as const,
    ],
  ])("%s なら出さない", (_, state) => {
    expect(displayedPosition(state)).toBeNull();
  });
});

describe("nextHeading", () => {
  it("新しい向きが出たら、それにする", () => {
    expect(nextHeading(10, 90)).toBe(90);
    expect(nextHeading(null, 0)).toBe(0);
  });

  it("新しい向きが出なければ、最後の向きを保つ", () => {
    expect(nextHeading(90, null)).toBe(90);
  });

  it("一度も向きが出ていなければ null", () => {
    expect(nextHeading(null, null)).toBeNull();
  });
});

describe("circleRing", () => {
  const center: Position = [0, 0];

  it("閉じた 65 点の輪にする", () => {
    const ring = circleRing(center, 25);
    expect(ring).toHaveLength(65);
    expect(ring[64]).toEqual(ring[0]);
  });

  it("すべての点が中心から半径の距離にある（赤道上）", () => {
    const meters = 25;
    for (const [lng, lat] of circleRing(center, meters)) {
      const distance = Math.hypot(lng, lat) * 111_320;
      expect(distance).toBeCloseTo(meters, 6);
    }
  });

  it("緯度が高いほど、経度の幅を広げる", () => {
    const ring = circleRing([0, 60], 25);
    const east = ring[0][0];
    // cos(60°) = 0.5 なので、経度の幅は赤道の 2 倍。
    expect(east).toBeCloseTo((25 / 111_320) * 2, 10);
  });
});

describe("isInsideCampus", () => {
  const outer: Position[] = [
    [0, 0],
    [10, 0],
    [10, 10],
    [0, 10],
    [0, 0],
  ];
  const hole: Position[] = [
    [4, 4],
    [6, 4],
    [6, 6],
    [4, 6],
    [4, 4],
  ];
  const boundary: CampusBoundary = {
    type: "MultiPolygon",
    coordinates: [
      [outer, hole],
      [
        [
          [20, 0],
          [30, 0],
          [30, 10],
          [20, 0],
        ],
      ],
    ],
  };

  it.each([
    ["1 つ目の多角形の中", [2, 2], true],
    ["2 つ目の多角形の中", [28, 2], true],
    ["穴の中", [5, 5], false],
    ["どの多角形の外", [15, 5], false],
    ["遠く離れた所", [-50, -50], false],
  ] as const)("%s → %s", (_, point, expected) => {
    expect(isInsideCampus([point[0], point[1]], boundary)).toBe(expected);
  });
});
