import { describe, expect, it } from "vitest";
import type { DropMarker } from "@/lib/map/markers";
import { planOpen } from "./open";

// 座標と ID はダミー値（赤道付近）だけを使う。緯度 0.0001 度はおよそ 11m。
const ID = "00000000-0000-4000-8000-00000000000a";
const marker: DropMarker = { id: ID, lat: 0, lng: 0, expiresAt: 0 };
const near = { lat: 0.0002, lng: 0, accuracyM: 10 }; // およそ 22m
const far = { lat: 0.001, lng: 0, accuracyM: 10 }; // およそ 111m

describe("planOpen", () => {
  it("粒の一覧を読み終えていなければ待つ", () => {
    expect(
      planOpen({ markers: null, id: ID, position: near, block: null }),
    ).toEqual({ kind: "wait" });
  });

  it("25m ＋ 誤差以内で、拾えない理由がなければ拾う", () => {
    expect(
      planOpen({ markers: [marker], id: ID, position: near, block: null }),
    ).toEqual({ kind: "catch" });
  });

  it("遠ければ GET で確かめ、拾っていなければ B2", () => {
    expect(
      planOpen({ markers: [marker], id: ID, position: far, block: null }),
    ).toEqual({ kind: "fetch", notCaught: "far" });
  });

  it("誤差が大きいほど、拾える範囲は広がる", () => {
    expect(
      planOpen({
        markers: [marker],
        id: ID,
        position: { ...far, accuracyM: 90 },
        block: null,
      }),
    ).toEqual({ kind: "catch" });
  });

  it("25m 以内でも拾えない理由があれば、GET で確かめ、拾っていなければ理由を出す", () => {
    expect(
      planOpen({
        markers: [marker],
        id: ID,
        position: near,
        block: { kind: "offline" },
      }),
    ).toEqual({ kind: "fetch", notCaught: "blocked" });
  });

  it("位置がなければ GET で確かめ、拾っていなければ位置を待つよう伝える", () => {
    expect(
      planOpen({
        markers: [marker],
        id: ID,
        position: null,
        block: { kind: "no_position", searching: true },
      }),
    ).toEqual({ kind: "fetch", notCaught: "no_position" });
  });

  it("一覧にない粒は GET だけで判断し、拾っていなければ溶けたとする", () => {
    expect(
      planOpen({ markers: [], id: ID, position: near, block: null }),
    ).toEqual({ kind: "fetch", notCaught: "gone" });
  });
});
