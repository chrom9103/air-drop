import { describe, expect, it } from "vitest";
import type { GeoPosition, GeolocationState } from "@/lib/geolocation/state";
import type { CampusBoundary } from "@/lib/map/campus";
import {
  mapStatus,
  type MapStatusInput,
  staleLabel,
  staleSince,
} from "./map-status";

// 座標はダミー値だけを使う。キャンパスは (0,0)〜(1,1) の正方形とする。
const campus: CampusBoundary = {
  type: "MultiPolygon",
  coordinates: [
    [
      [
        [0, 0],
        [1, 0],
        [1, 1],
        [0, 1],
        [0, 0],
      ],
    ],
  ],
};

const inside: GeoPosition = {
  lat: 0.5,
  lng: 0.5,
  accuracyM: 10,
  timestamp: 1000,
  heading: null,
};

const stale: GeolocationState = {
  status: "error",
  reason: "timeout",
  lastPosition: inside,
};

function input(overrides: Partial<MapStatusInput> = {}): MapStatusInput {
  return {
    geo: { status: "ready", position: inside },
    campus,
    online: true,
    maxAccuracyM: 50,
    markersFailed: false,
    ...overrides,
  };
}

describe("mapStatus", () => {
  it("何も問題がなければ出さない", () => {
    expect(mapStatus(input())).toBeNull();
  });

  it("拒否されていれば、オフラインより先に警告の帯を出す", () => {
    expect(
      mapStatus(
        input({ geo: { status: "error", reason: "denied" }, online: false }),
      ),
    ).toEqual({ kind: "warning", block: { kind: "denied" } });
  });

  it("取れず直前の位置もなければ、警告の帯を出す", () => {
    expect(
      mapStatus(input({ geo: { status: "error", reason: "unavailable" } })),
    ).toEqual({
      kind: "warning",
      block: { kind: "no_position", searching: false },
    });
  });

  it("探している途中でも、オフラインなら帯を出す（札より帯を優先する）", () => {
    expect(
      mapStatus(input({ geo: { status: "locating" }, online: false })),
    ).toEqual({ kind: "warning", block: { kind: "offline" } });
  });

  it("オフラインなら、誤差やキャンパスより先に出す", () => {
    expect(
      mapStatus(
        input({
          online: false,
          geo: { status: "ready", position: { ...inside, lat: 5 } },
        }),
      ),
    ).toEqual({ kind: "warning", block: { kind: "offline" } });
  });

  it("キャンパスの外なら、警告の帯を出す", () => {
    expect(
      mapStatus(
        input({ geo: { status: "ready", position: { ...inside, lat: 5 } } }),
      ),
    ).toEqual({ kind: "warning", block: { kind: "out_of_campus" } });
  });

  it("粒を読めなかったときは、警告がなければエラーの帯を出す", () => {
    expect(mapStatus(input({ markersFailed: true }))).toEqual({
      kind: "markers_failed",
    });
  });

  it("粒を読めなくても、警告の帯を優先する", () => {
    expect(mapStatus(input({ markersFailed: true, online: false }))).toEqual({
      kind: "warning",
      block: { kind: "offline" },
    });
  });

  it("探している途中は、白い札を出す", () => {
    expect(mapStatus(input({ geo: { status: "locating" } }))).toEqual({
      kind: "locating",
    });
  });

  it("粒を読めないときは、探している札よりエラーの帯を出す", () => {
    expect(
      mapStatus(input({ geo: { status: "locating" }, markersFailed: true })),
    ).toEqual({ kind: "markers_failed" });
  });

  it("直前の位置で表示しているときは、その時刻の白い札を出す", () => {
    expect(mapStatus(input({ geo: stale }))).toEqual({
      kind: "stale",
      since: 1000,
    });
  });

  it("直前の位置がキャンパスの外なら、札より警告の帯を出す", () => {
    expect(
      mapStatus(
        input({
          geo: { ...stale, lastPosition: { ...inside, lat: 5 } },
        }),
      ),
    ).toEqual({ kind: "warning", block: { kind: "out_of_campus" } });
  });
});

describe("staleSince", () => {
  it("取れず直前の位置があるときだけ、その時刻を返す", () => {
    expect(staleSince(stale)).toBe(1000);
    expect(staleSince({ status: "error", reason: "timeout" })).toBeNull();
    expect(staleSince({ status: "ready", position: inside })).toBeNull();
    expect(staleSince({ status: "error", reason: "denied" })).toBeNull();
  });
});

describe("staleLabel", () => {
  const since = 1_000_000;

  it("1 分未満は「1分以内」", () => {
    expect(staleLabel(since, since + 59_999)).toBe("1分以内の位置");
    expect(staleLabel(since, since - 5_000)).toBe("1分以内の位置");
  });

  it("1 時間未満は分で数える（切り捨て）", () => {
    expect(staleLabel(since, since + 60_000)).toBe("1分前の位置");
    expect(staleLabel(since, since + 59 * 60_000 + 59_999)).toBe(
      "59分前の位置",
    );
  });

  it("1 時間以上は時間で数える", () => {
    expect(staleLabel(since, since + 3 * 60 * 60_000)).toBe("3時間前の位置");
  });
});
