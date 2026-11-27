"use client";

import { AnimatePresence } from "motion/react";
import type { ReactNode } from "react";
import type { ListView } from "@/hooks/use-list-view";
import type { DropListItem } from "@/lib/drop/list";
import { ListBand } from "./list-band";
import { ListHeader, ListLoading } from "./list-parts";
import { SortMenu } from "./sort-menu";

type Props = {
  view: ListView;
  // 空のとき（ListEmpty）。
  empty: ReactNode;
  // 1 行（motion.li の部品）。key に行の ID を付けて返す（消えるときのたたみに使う）。
  renderRow: (item: DropListItem) => ReactNode;
};

// 一覧（D1・D2）の中身。上の帯 → 読み込み中・空・件数と並び替えと行、の順に出す。
// 知らせ（「このDropは空気に溶けました」）は、シートを閉じても残るよう ListsSheet がシートの外に出す。
// 並び順は、読み込みが終わるまで押せない。空のときは出さない。
export function ListBody({ view, empty, renderRow }: Props) {
  const { items, drops, sorting } = view;
  const sortMenu = (disabled: boolean) => (
    <SortMenu
      sort={sorting.sort}
      onSelect={sorting.select}
      nearDisabled={!sorting.nearAvailable}
      disabled={disabled}
    />
  );

  return (
    <>
      <ListBand band={view.band} onReload={drops.reload} />
      {items === null ? (
        drops.state.loading && <ListLoading sortMenu={sortMenu(true)} />
      ) : items.length === 0 ? (
        empty
      ) : (
        <>
          <ListHeader sortMenu={sortMenu(false)}>{items.length}件</ListHeader>
          <ul className="-mx-4 m-0 list-none border-t border-divider p-0">
            <AnimatePresence initial={false}>
              {items.map(renderRow)}
            </AnimatePresence>
          </ul>
        </>
      )}
    </>
  );
}
