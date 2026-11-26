"use client";

import { useState } from "react";
import type { DropListItem } from "@/lib/api/generated/models";
import {
  chooseSort,
  INITIAL_SORT,
  type ListSort,
  sortItems,
  type SortState,
} from "@/lib/drop/list-sort";
import type { LatLng } from "@/lib/map/geo";

export type ListSortControls = {
  sort: ListSort;
  // 並び順に合わせた行。items が null なら null。
  items: DropListItem[] | null;
  // 近い順を選べるか（現在地が分かるか）。
  nearAvailable: boolean;
  select: (kind: ListSort) => void;
};

// 一覧（D1・D2）の並び替えの状態（並べ方は lib/drop/list-sort.ts）。
// 開くたびに寿命が短い順から始める。近い順は選んだときの並びを保ち、開いている間は並べ直さない。
// 現在地が分からなくなったら、寿命が短い順に戻す。
// items は寿命が短い順（visibleItems の結果）で渡す。
export function useListSort(
  open: boolean,
  items: readonly DropListItem[] | null,
  position: LatLng | null,
): ListSortControls {
  const [sort, setSort] = useState<SortState>(INITIAL_SORT);
  // 開いたときに戻す。effect でなく描画中に直す（開いた直後に、前の並びで一度描かないため）。
  const [wasOpen, setWasOpen] = useState(open);
  if (wasOpen !== open) {
    setWasOpen(open);
    if (open && sort !== INITIAL_SORT) setSort(INITIAL_SORT);
  }
  if (sort.kind === "near" && position === null) setSort(INITIAL_SORT);

  return {
    sort: sort.kind,
    items: items && sortItems(items, sort),
    nearAvailable: position !== null,
    select: (kind) => setSort(chooseSort(kind, items ?? [], position)),
  };
}
