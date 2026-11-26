// 一覧（D1・D2）の並び替え（デザインキャンバス「D2 拾ったDrop：近い順」のメモ）。
// React やブラウザに依存しないので、node のテストで確かめる。
// 位置は個人情報なので、console に出さない（docs/logging-and-errors.md）。

import type { DropListItem } from "@/lib/api/generated/models";
import { distanceM, type LatLng } from "@/lib/map/geo";

// expiry：寿命が短い順（はじめはこちら）。near：近い順。
export type ListSort = "expiry" | "near";

export const SORT_LABELS: Record<ListSort, string> = {
  expiry: "寿命が短い順",
  near: "近い順",
};

// 地図に出しているぼかした位置（display_position）までの距離（m）。
// 正確な位置は API が返さないので、目安にしかならない。
export function itemDistanceM(item: DropListItem, position: LatLng): number {
  return distanceM(position, item.display_position);
}

// 近い順の並び（ID の列）。25m 以内（in_range が true）の物を先頭に、その中と残りはそれぞれ距離の順に並べる。
// ぼかした位置から測った距離と、正確な位置での判定（in_range）が食い違って見えないようにするため。
// 同じ距離なら ID の順にして、並びが揺れないようにする。
export function nearOrder(
  items: readonly DropListItem[],
  position: LatLng,
): string[] {
  return items
    .map((item) => ({
      id: item.id,
      inRange: item.in_range === true,
      distance: itemDistanceM(item, position),
    }))
    .sort(
      (a, b) =>
        Number(b.inRange) - Number(a.inRange) ||
        a.distance - b.distance ||
        a.id.localeCompare(b.id),
    )
    .map((entry) => entry.id);
}

// order の順に並べる。order にない行（並べたあとに読み直して増えた物）は、もとの順のまま後ろに付ける。
// 開いている間は並べ直さない（押す前に行が動かないように）ため、近い順はこの形で保つ。
export function applyOrder(
  items: readonly DropListItem[],
  order: readonly string[],
): DropListItem[] {
  const rank = new Map(order.map((id, i) => [id, i]));
  return items
    .map((item, i) => ({ item, i, rank: rank.get(item.id) }))
    .sort((a, b) => {
      if (a.rank !== undefined && b.rank !== undefined) return a.rank - b.rank;
      if (a.rank !== undefined) return -1;
      if (b.rank !== undefined) return 1;
      return a.i - b.i;
    })
    .map((entry) => entry.item);
}

// 行に出す距離（案）。10m 単位で丸め、最小は「約 30m」（25m 以内は「25m以内」と出すため）。
// 1km 以上は「1km 以上」（B2 の distanceLabel と同じ）。
export function listDistanceLabel(meters: number): string {
  const rounded = Math.max(30, Math.round(meters / 10) * 10);
  if (rounded >= 1000) return "1km 以上";
  return `約 ${rounded}m`;
}

// 並び替えの状態。近い順は、選んだときの並び（ID の列）を持つ。
export type SortState = { kind: ListSort; order: readonly string[] };

// はじめは寿命が短い順（開くたびにここから始める。選んだ順を覚えておくかは未決）。
export const INITIAL_SORT: SortState = { kind: "expiry", order: [] };

// 並び順を選んだ。近い順は、そのときの位置で並べる（選び直したら並べ直す）。位置がなければ寿命が短い順。
export function chooseSort(
  kind: ListSort,
  items: readonly DropListItem[],
  position: LatLng | null,
): SortState {
  if (kind === "near" && position) {
    return { kind, order: nearOrder(items, position) };
  }
  return INITIAL_SORT;
}

// 並び順に合わせて並べる。items は寿命が短い順（visibleItems の結果）で渡す。
export function sortItems(
  items: readonly DropListItem[],
  sort: SortState,
): DropListItem[] {
  return sort.kind === "near" ? applyOrder(items, sort.order) : [...items];
}

// 行に出す距離。現在地が分からなければ null。25m 以内（in_range が true）なら、距離でなく「25m以内」。
// ぼかした位置から測った距離と、正確な位置での判定が食い違って見えないようにするため。
export function rowDistanceLabel(
  item: DropListItem,
  position: LatLng | null,
): string | null {
  if (!position) return null;
  if (item.in_range === true) return "25m以内";
  return listDistanceLabel(itemDistanceM(item, position));
}
