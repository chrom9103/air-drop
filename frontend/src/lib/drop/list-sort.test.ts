import { describe, expect, it } from "vitest";
import type { DropListItem } from "@/lib/api/generated/models";
import {
  applyOrder,
  itemDistanceM,
  listDistanceLabel,
  nearOrder,
} from "./list-sort";

// 座標・ID・中身はダミー値だけを使う。
const HERE = { lat: 35.5667, lng: 139.4025 };
// 緯度 0.0001 度はおよそ 11m。
function item(
  id: string,
  northM: number,
  inRange: boolean | null = false,
): DropListItem {
  return {
    id: `00000000-0000-4000-8000-00000000000${id}`,
    expires_at: "2026-01-01T03:00:00Z",
    display_name: "なまえ",
    preview: { text: "あ", has_image: false, has_audio: false },
    display_position: { lat: HERE.lat + northM / 111_000, lng: HERE.lng },
    in_range: inRange,
  };
}

const ids = (items: { id: string }[]) => items.map((i) => i.id.slice(-1));

describe("itemDistanceM", () => {
  it("ぼかした位置までの距離", () => {
    expect(itemDistanceM(item("a", 100), HERE)).toBeCloseTo(100, -1);
  });
});

describe("nearOrder", () => {
  it("25m 以内の物を先頭に、それぞれ距離の順に並べる", () => {
    const items = [
      item("a", 300),
      item("b", 60),
      // ぼかした位置では遠く見えても、正確な位置で 25m 以内なら先頭にする。
      item("c", 80, true),
      item("d", 10, true),
    ];
    expect(nearOrder(items, HERE).map((id) => id.slice(-1))).toEqual([
      "d",
      "c",
      "b",
      "a",
    ]);
  });

  it("同じ距離なら ID の順", () => {
    expect(
      nearOrder([item("b", 50), item("a", 50)], HERE).map((id) => id.slice(-1)),
    ).toEqual(["a", "b"]);
  });
});

describe("applyOrder", () => {
  it("order の順に並べ、order にない行はもとの順で後ろに付ける", () => {
    const [a, b, c, d] = [
      item("a", 0),
      item("b", 0),
      item("c", 0),
      item("d", 0),
    ];
    expect(ids(applyOrder([a, d, b, c], [c.id, a.id]))).toEqual([
      "c",
      "a",
      "d",
      "b",
    ]);
  });

  it("order にあっても一覧にない行は出さない", () => {
    const a = item("a", 0);
    expect(ids(applyOrder([a], [item("b", 0).id, a.id]))).toEqual(["a"]);
  });
});

describe("listDistanceLabel", () => {
  it.each([
    [0, "約 30m"],
    [26, "約 30m"],
    [64, "約 60m"],
    [65, "約 70m"],
    [123, "約 120m"],
    [994, "約 990m"],
    [995, "1km 以上"],
    [1500, "1km 以上"],
  ])("%d m は「%s」", (meters, label) => {
    expect(listDistanceLabel(meters)).toBe(label);
  });
});
