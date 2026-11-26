import { describe, expect, it } from "vitest";
import type { VisibleMarker } from "./markers";
import { heldMarkers, NO_HOLD, toMarkerHold } from "./marker-hold";

// 座標と ID はダミー値だけを使う。
function marker(n: number): VisibleMarker {
  return {
    id: `00000000-0000-4000-8000-00000000000${n}`,
    lat: 0,
    lng: 0,
    expiresAt: 0,
    stage: 1,
  };
}

const a = marker(1);
const b = marker(2);
const c = marker(3);

describe("heldMarkers", () => {
  it("止めていなければ、そのまま出す", () => {
    expect(heldMarkers([a, b], NO_HOLD)).toEqual([a, b]);
  });

  it("送っている間は、送り始めたときになかった粒を出さない", () => {
    const hold = toMarkerHold({ kind: "new" }, [a]);
    expect(heldMarkers([a, b, c], hold)).toEqual([a]);
  });

  it("送り始めたときにあった粒は、更新されても出す", () => {
    const hold = toMarkerHold({ kind: "new" }, [a, b]);
    const updated = { ...b, stage: 2 as const };
    expect(heldMarkers([a, updated], hold)).toEqual([a, updated]);
  });

  it("演出の間は、自分の粒だけを出さない", () => {
    const hold = toMarkerHold({ kind: "one", id: b.id }, [a]);
    expect(heldMarkers([a, b, c], hold)).toEqual([a, c]);
  });

  it("止めるのをやめたら、すべて出す", () => {
    expect(heldMarkers([a, b], toMarkerHold({ kind: "none" }, [a]))).toEqual([
      a,
      b,
    ]);
  });
});
