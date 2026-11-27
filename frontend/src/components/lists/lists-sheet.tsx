"use client";

import { useState } from "react";
import { useClearDropListsOnLeave } from "@/hooks/use-drop-list";
import { useTimedMessage } from "@/hooks/use-timed-message";
import { LIST_NOTICE_MS } from "@/lib/drop/list-config";
import type { SheetName } from "@/lib/overlay/query";
import { Toast } from "@/components/ui/toast";
import { LIST_TABS, ListSheet } from "./list-sheet";
import { MineList } from "./mine-list";
import { PickedList } from "./picked-list";

type ListName = (typeof LIST_TABS)[number]["sheet"];

function isListName(sheet: SheetName | null): sheet is ListName {
  return LIST_TABS.some((tab) => tab.sheet === sheet);
}

type Props = {
  // いま開いているシート（?sheet=...）。一覧（LIST_TABS）でなければ閉じる。
  sheet: SheetName | null;
  // 上に B4（?drop=<id>）が重なっているか。
  covered: boolean;
  // 削除の確かめ（?confirm=delete）を開いているか。
  confirmOpen: boolean;
  onClose: () => void;
  onSelectTab: (sheet: SheetName) => void;
  onOpenDrop: (id: string) => void;
  // D2 の「地図で見る」。一覧を閉じてから B4 を開く。
  onShowOnMap: (id: string) => void;
  onPost: () => void;
  onOpenConfirm: () => void;
  onCloseConfirm: () => void;
  onLoginRequired: () => void;
  onOnboardingRequired: () => void;
};

// 一覧（D1・D2）のシート。地図の上に常に付けておき、シートの枠は 1 つにして、中身だけをタブで差し替える
// （タブを切り替えるたびに、シートが閉じて開き直さないように）。中身の部品はタブを開いている間だけ付く。
// 外れたら（ログインや A4 に移ったら）、D1・D2 の一覧をメモリから消す。
// 知らせ（「このDropは空気に溶けました」）はシートの外に出す（閉じても 3 秒は残し、シートより前に重ねる）。
export function ListsSheet({
  sheet,
  covered,
  confirmOpen,
  onClose,
  onSelectTab,
  onOpenDrop,
  onShowOnMap,
  onPost,
  onOpenConfirm,
  onCloseConfirm,
  onLoginRequired,
  onOnboardingRequired,
}: Props) {
  useClearDropListsOnLeave();
  const [notice, showNotice] = useTimedMessage(LIST_NOTICE_MS);
  const current = isListName(sheet) ? sheet : null;
  // 閉じていく途中（シートが下へ動いている間）も、最後に開いていたタブの中身を出す。
  const [last, setLast] = useState<ListName>(current ?? LIST_TABS[0].sheet);
  if (current !== null && current !== last) setLast(current);
  const shown = current ?? last;

  return (
    <>
      <ListSheet
        open={current !== null}
        current={shown}
        onSelect={onSelectTab}
        onClose={onClose}
      >
        {shown === "picked" && (
          <PickedList
            covered={covered}
            onOpenDrop={onOpenDrop}
            onShowOnMap={onShowOnMap}
            onClose={onClose}
            onLoginRequired={onLoginRequired}
            onOnboardingRequired={onOnboardingRequired}
            onGone={showNotice}
          />
        )}
        {shown === "mine" && (
          <MineList
            covered={covered}
            confirmOpen={confirmOpen}
            onOpenDrop={onOpenDrop}
            onPost={onPost}
            onOpenConfirm={onOpenConfirm}
            onCloseConfirm={onCloseConfirm}
            onLoginRequired={onLoginRequired}
            onOnboardingRequired={onOnboardingRequired}
            onGone={showNotice}
          />
        )}
      </ListSheet>
      <Toast message={notice} />
    </>
  );
}
