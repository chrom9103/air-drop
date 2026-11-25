import { describe, expect, it } from "vitest";
import type { DropMarker } from "@/lib/map/markers";
import { notCaughtTitle, notCaughtView } from "./not-caught";

// 座標と ID はダミー値（赤道付近）だけを使う。緯度 0.0001 度はおよそ 11m。
const marker: DropMarker = {
  id: "00000000-0000-4000-8000-00000000000a",
  lat: 0,
  lng: 0,
  expiresAt: 0,
};
const near = { lat: 0.0002, lng: 0, accuracyM: 10 }; // およそ 22m
const far = { lat: 0.001, lng: 0, accuracyM: 10 }; // およそ 111m

describe("notCaughtView", () => {
  it("粒が一覧から消えていれば、溶けた（見出しも「Drop」）", () => {
    const view = notCaughtView(null, near, null);
    expect(view).toEqual({ kind: "gone" });
    expect(notCaughtTitle(view)).toBe("Drop");
  });

  it("近くて理由がなければ、拾える", () => {
    const view = notCaughtView(marker, near, null);
    expect(view).toEqual({ kind: "catchable", position: near });
    expect(notCaughtTitle(view)).toBe("近くのDrop");
  });

  it("遠ければ、理由があっても B2（距離と方角）", () => {
    const view = notCaughtView(marker, far, { kind: "offline" });
    expect(view).toEqual({ kind: "far", position: far, marker });
    expect(notCaughtTitle(view)).toBe("まだ遠いDrop");
  });

  it("近くても理由があれば、理由を出す", () => {
    const view = notCaughtView(marker, near, {
      kind: "low_accuracy",
      accuracyM: 70,
    });
    expect(view).toEqual({
      kind: "blocked",
      block: { kind: "low_accuracy", accuracyM: 70 },
    });
    expect(notCaughtTitle(view)).toBe("いまは拾えません");
  });

  it("位置がなく理由があれば、理由を出す", () => {
    expect(notCaughtView(marker, null, { kind: "denied" })).toEqual({
      kind: "blocked",
      block: { kind: "denied" },
    });
  });

  it("位置も理由もなければ、位置を待つ", () => {
    expect(notCaughtView(marker, null, null)).toEqual({ kind: "no_position" });
  });

  it("歩いて近づけば、遠いから拾えるに変わる", () => {
    expect(notCaughtView(marker, far, null).kind).toBe("far");
    expect(notCaughtView(marker, near, null).kind).toBe("catchable");
  });
});
