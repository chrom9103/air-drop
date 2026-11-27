"use client";

import { useState } from "react";
import { Button } from "@/components/ui/button";
import { myDropsSource } from "@/hooks/use-drop-list";
import { useListView } from "@/hooks/use-list-view";
import { getErrorMessage } from "@/lib/api/error-messages";
import type { DropListItem } from "@/lib/drop/list";
import { rowDistanceLabel } from "@/lib/drop/list-sort";
import { DeleteConfirm } from "./delete-confirm";
import { ListBody } from "./list-body";
import { ListEmpty } from "./list-parts";
import { MineRow } from "./mine-row";

type Props = {
  // 上に B4（?drop=<id>）が重なっているか。
  covered: boolean;
  // 削除の確かめ（?confirm=delete）を開いているか。
  confirmOpen: boolean;
  // 行を押した。B4（?drop=<id>）を開く。
  onOpenDrop: (id: string) => void;
  // 空のときの「Dropを置く」。C1 を開く。
  onPost: () => void;
  onOpenConfirm: () => void;
  onCloseConfirm: () => void;
  onLoginRequired: () => void;
  onOnboardingRequired: () => void;
  // 見られなくなった Drop の行を消した。message を知らせる。
  onGone: (message: string) => void;
};

// 自分の Drop（D1、docs/pages/lists.md、デザインキャンバス「D1 自分のDrop」と「D1・D2 の正常系以外」）の中身。
// 一覧のシート（ListsSheet）の「自分のDrop」タブを開いている間だけ付く。
// 読む・並べる・帯は useListView、中身の並びは ListBody、行は MineRow、削除の確かめは DeleteConfirm。
// 非表示の Drop は API が返さないので、出さない（#225）。表示名は出さない（すべて自分のため）。
export function MineList({
  covered,
  confirmOpen,
  onOpenDrop,
  onPost,
  onOpenConfirm,
  onCloseConfirm,
  onLoginRequired,
  onOnboardingRequired,
  onGone,
}: Props) {
  const view = useListView(myDropsSource, {
    covered,
    onLoginRequired,
    onOnboardingRequired,
    onGone,
  });
  const { drops, items, online, position, block } = view;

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

  return (
    <>
      <ListBody
        view={view}
        empty={
          <ListEmpty
            title="置いているDropはありません"
            action={<Button onClick={onPost}>Dropを置く</Button>}
          >
            置いたDropは、寿命が尽きるとここから消えます
          </ListEmpty>
        }
        renderRow={(item) => (
          <MineRow
            key={item.id}
            item={item}
            now={view.now}
            status={drops.state.rows.get(item.id) ?? null}
            distance={rowDistanceLabel(item, position)}
            distanceFirst={view.sorting.sort === "near"}
            // オフラインのときは送れないので、O2 ボタンを出さない。
            showO2={online && item.in_range === true}
            o2={{
              position,
              block,
              onSent: (expiresAt) => drops.extend(item.id, expiresAt),
              onGone: () => drops.drop(item.id, getErrorMessage("not_found")),
              onLoginRequired,
              onOnboardingRequired,
            }}
            onOpen={() => onOpenDrop(item.id)}
            onDelete={() => {
              setTarget(item);
              onOpenConfirm();
            }}
          />
        )}
      />
      <DeleteConfirm
        open={confirmOpen && confirmTarget !== null}
        target={confirmTarget}
        onCancel={closeConfirm}
        onDelete={() => {
          closeConfirm();
          if (confirmTarget) drops.remove(confirmTarget.id);
        }}
      />
    </>
  );
}
