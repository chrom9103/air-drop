"use client";

import { AnimatePresence } from "motion/react";
import { useState } from "react";
import { useMapContext } from "@/components/map/map-context";
import { Button } from "@/components/ui/button";
import { useGeolocation } from "@/hooks/use-geolocation";
import { useListSort } from "@/hooks/use-list-sort";
import { myDropsSource, useDropList } from "@/hooks/use-drop-list";
import { useNow } from "@/hooks/use-now";
import { useOnline } from "@/hooks/use-online";
import { useTimedMessage } from "@/hooks/use-timed-message";
import { getErrorMessage } from "@/lib/api/error-messages";
import { listBand } from "@/lib/drop/list-band";
import { LIST_NOTICE_MS, LIST_TICK_MS } from "@/lib/drop/list-config";
import { rowDistanceLabel } from "@/lib/drop/list-sort";
import { type DropListItem, visibleItems } from "@/lib/drop/list";
import { actionBlock } from "@/lib/location/action-block";
import { MAX_ACCURACY_M } from "@/lib/location/config";
import { displayedPosition } from "@/lib/map/location";
import type { SheetName } from "@/lib/overlay/query";
import { DeleteConfirm } from "./delete-confirm";
import { ListBand } from "./list-band";
import { ListEmpty, ListHeader, ListLoading, ListToast } from "./list-parts";
import { ListSheet } from "./list-sheet";
import { MineRow } from "./mine-row";
import { SortMenu } from "./sort-menu";

type Props = {
  // ?sheet=mine を開いているか。
  open: boolean;
  // 上に B4（?drop=<id>）が重なっているか。
  covered: boolean;
  // 削除の確かめ（?confirm=delete）を開いているか。
  confirmOpen: boolean;
  onClose: () => void;
  onSelectTab: (sheet: SheetName) => void;
  // 行を押した。B4（?drop=<id>）を開く。
  onOpenDrop: (id: string) => void;
  // 空のときの「Dropを置く」。C1 を開く。
  onPost: () => void;
  onOpenConfirm: () => void;
  onCloseConfirm: () => void;
  onLoginRequired: () => void;
  onOnboardingRequired: () => void;
};

// 自分の Drop（D1、docs/pages/lists.md、デザインキャンバス「D1 自分のDrop」と「D1・D2 の正常系以外」）。
// ここでは、いまの状態からどの部品を出すかだけを決める。
// - いつ読むか・削除：useDropList（状態は lib/drop/list-store.ts）
// - 並び替え：useListSort（並べ方は lib/drop/list-sort.ts）
// - どの帯を出すか：listBand（lib/drop/list-band.ts）
// - 行：MineRow、削除の確かめ：DeleteConfirm
// 非表示の Drop は API が返さないので、出さない（#225）。表示名は出さない（すべて自分のため）。
export function MineSheet({
  open,
  covered,
  confirmOpen,
  onClose,
  onSelectTab,
  onOpenDrop,
  onPost,
  onOpenConfirm,
  onCloseConfirm,
  onLoginRequired,
  onOnboardingRequired,
}: Props) {
  const geo = useGeolocation(open);
  const online = useOnline();
  const { campus } = useMapContext();
  const now = useNow(LIST_TICK_MS);
  const position = displayedPosition(geo);
  const block = actionBlock({
    geo,
    campus,
    online,
    maxAccuracyM: MAX_ACCURACY_M,
  });

  const [notice, showNotice] = useTimedMessage(LIST_NOTICE_MS);
  const drops = useDropList(myDropsSource, {
    open,
    covered,
    position,
    online,
    onLoginRequired,
    onOnboardingRequired,
    onGone: showNotice,
  });
  const { state } = drops;
  const sorting = useListSort(
    open,
    state.items && visibleItems(state.items, now),
    position,
  );
  const items = sorting.items;

  // 削除を確かめている行。リロードではモーダルを開き直さないので（use-overlay.ts）、メモリにだけ持つ。
  // 閉じたら消す。閉じると履歴を戻るので、進むボタンで ?confirm=delete がまた開くことがあるため。
  // 今の一覧にない行（削除した・寿命が尽きた）の確かめは出さない。
  const [target, setTarget] = useState<DropListItem | null>(null);
  const confirmTarget =
    target && items?.some((item) => item.id === target.id) ? target : null;
  function closeConfirm() {
    setTarget(null);
    onCloseConfirm();
  }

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
      <ListSheet
        open={open}
        current="mine"
        onSelect={onSelectTab}
        onClose={onClose}
      >
        <ListBand
          band={listBand({
            online,
            failed: state.failed,
            loadedAt: state.loadedAt,
            block: items && items.length > 0 ? block : null,
            now,
          })}
          onReload={drops.reload}
        />
        {items === null ? (
          // 並び順は、読み込みが終わるまで押せない。
          state.loading && <ListLoading sortMenu={sortMenu(true)} />
        ) : items.length === 0 ? (
          // 空のときは、並び替えを出さない。
          <ListEmpty
            title="置いているDropはありません"
            action={<Button onClick={onPost}>Dropを置く</Button>}
          >
            置いたDropは、寿命が尽きるとここから消えます
          </ListEmpty>
        ) : (
          <>
            <ListHeader sortMenu={sortMenu(false)}>{items.length}件</ListHeader>
            <ul className="-mx-4 m-0 list-none border-t border-divider p-0">
              <AnimatePresence initial={false}>
                {items.map((item) => (
                  <MineRow
                    key={item.id}
                    item={item}
                    now={now}
                    status={state.rows.get(item.id) ?? null}
                    distance={rowDistanceLabel(item, position)}
                    distanceFirst={sorting.sort === "near"}
                    // オフラインのときは送れないので、O2 ボタンを出さない。
                    showO2={online && item.in_range === true}
                    o2={{
                      position,
                      block,
                      onSent: (expiresAt) => drops.extend(item.id, expiresAt),
                      onGone: () =>
                        drops.drop(item.id, getErrorMessage("not_found")),
                      onLoginRequired,
                      onOnboardingRequired,
                    }}
                    onOpen={() => onOpenDrop(item.id)}
                    onDelete={() => {
                      setTarget(item);
                      onOpenConfirm();
                    }}
                  />
                ))}
              </AnimatePresence>
            </ul>
          </>
        )}
      </ListSheet>
      <DeleteConfirm
        open={open && confirmOpen && confirmTarget !== null}
        target={confirmTarget}
        onCancel={closeConfirm}
        onDelete={() => {
          closeConfirm();
          if (confirmTarget) drops.remove(confirmTarget.id);
        }}
      />
      <ListToast message={notice} />
    </>
  );
}
