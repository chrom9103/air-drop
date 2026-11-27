"use client";

import { motion } from "motion/react";
import { useId } from "react";
import {
  O2Reason,
  O2SendButton,
  type O2SendOptions,
  useO2Sender,
} from "@/components/drop/o2-button";
import { joinClassNames } from "@/components/ui/class-names";
import { TrashIcon } from "@/components/ui/icons";
import { ROW_COLLAPSE_S, ROW_EXPIRE_S } from "@/lib/drop/list-config";
import {
  type DropListItem,
  isExpiringSoon,
  listRemainingLabel,
  previewLabel,
} from "@/lib/drop/list";
import type { RowStatus } from "@/lib/drop/list-store";
import { markerStage } from "@/lib/map/markers";
import { ListRowMeta, ListRowTitle, RowAlert, StageIcon } from "./list-parts";

type Props = {
  item: DropListItem;
  now: number;
  // 削除の状態。なければ null。
  status: RowStatus | null;
  // 距離（「約 60m」「25m以内」）。現在地が分からなければ null。
  distance: string | null;
  // 距離を残り寿命より先に出すか（近い順のとき）。
  distanceFirst: boolean;
  // O2 ボタンを出すか（25m 以内でオンライン）。
  showO2: boolean;
  // O2 を送るのに使うもの（位置・位置の問題・送ったあとの呼び出し先）。
  o2: Omit<O2SendOptions, "dropId" | "near">;
  onOpen: () => void;
  onDelete: () => void;
};

// 自分の Drop の 1 行（D1）。押すと B4。右端に削除、その左に O2 ボタン（25m 以内のときだけ）。
// O2 の押せない理由・失敗の文言と、削除の失敗は、行の下に出す。
// 消えるときはたたむ（削除 0.2 秒、寿命が尽きたら薄くしてから 0.4 秒）。
export function MineRow({
  item,
  now,
  status,
  distance,
  distanceFirst,
  showO2,
  o2,
  onOpen,
  onDelete,
}: Props) {
  const titleId = useId();
  const o2ReasonId = useId();
  const deleting = status?.kind === "deleting";
  const sender = useO2Sender({ ...o2, dropId: item.id, near: showO2 });
  const expiresAt = Date.parse(item.expires_at);
  const label = previewLabel(item.preview);
  const o2Visible = showO2 && !deleting;

  return (
    <motion.li
      exit={{ opacity: 0, height: 0 }}
      transition={{ duration: deleting ? ROW_COLLAPSE_S : ROW_EXPIRE_S }}
      className="overflow-hidden border-b border-divider"
    >
      <div
        className={joinClassNames(
          "flex flex-col gap-1 px-4 py-3",
          deleting && "opacity-40",
        )}
        aria-busy={deleting || undefined}
      >
        <div className="flex items-center gap-2">
          <button
            type="button"
            onClick={onOpen}
            disabled={deleting}
            className="grid min-w-0 flex-1 cursor-pointer grid-cols-[32px_minmax(0,1fr)] items-start gap-3 bg-transparent p-0 text-left focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary disabled:cursor-default"
          >
            <StageIcon stage={markerStage(expiresAt, now) ?? 0} />
            <span className="flex min-w-0 flex-col gap-1">
              <ListRowTitle
                id={titleId}
                text={label.text}
                placeholder={label.placeholder}
              />
              {/* 本文があるときだけ、写真・音声の有無を印で添える（本文がなければ見出しで分かる）。 */}
              <ListRowMeta
                remaining={
                  listRemainingLabel(expiresAt, now) ?? "まもなく溶けます"
                }
                expiringSoon={isExpiringSoon(expiresAt, now)}
                distance={distance}
                distanceFirst={distanceFirst}
                hasImage={!label.placeholder && item.preview.has_image}
                hasAudio={!label.placeholder && item.preview.has_audio}
              />
            </span>
          </button>
          {o2Visible && (
            <O2SendButton sender={sender} reasonId={o2ReasonId} size="small" />
          )}
          <button
            type="button"
            aria-label="削除する"
            aria-describedby={titleId}
            onClick={onDelete}
            disabled={deleting}
            className="inline-flex size-11 shrink-0 cursor-pointer items-center justify-center bg-transparent text-ink-sub focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary disabled:cursor-default"
          >
            <TrashIcon />
          </button>
        </div>
        {o2Visible && (
          <O2Reason
            sender={sender}
            id={o2ReasonId}
            className="m-0 pl-11 text-xs text-ink-sub"
          />
        )}
        {status?.kind === "failed" && (
          <div className="pl-11">
            <RowAlert>{status.message}</RowAlert>
          </div>
        )}
      </div>
    </motion.li>
  );
}
