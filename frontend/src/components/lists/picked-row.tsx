"use client";

import { motion } from "motion/react";
import { useId } from "react";
import {
  O2Reason,
  O2SendButton,
  type O2SendOptions,
  useO2Sender,
} from "@/components/drop/o2-button";
import { MapPinIcon } from "@/components/ui/icons";
import {
  type DropListItem,
  isExpiringSoon,
  listRemainingLabel,
  previewLabel,
} from "@/lib/drop/list";
import { ROW_EXPIRE_S } from "@/lib/drop/list-config";
import { markerStage } from "@/lib/map/markers";
import { ListRowMeta, ListRowTitle, StageIcon } from "./list-parts";

type Props = {
  item: DropListItem;
  now: number;
  // 距離（「約 60m」「25m以内」）。現在地が分からなければ null。
  distance: string | null;
  // 距離を残り寿命より先に出すか（近い順のとき）。
  distanceFirst: boolean;
  // O2 ボタンを出すか（25m 以内でオンライン）。
  showO2: boolean;
  // O2 を送るのに使うもの（位置・位置の問題・送ったあとの呼び出し先）。
  o2: Omit<O2SendOptions, "dropId" | "near">;
  // 行を押した。B4 を開く（離れていても中身を読める）。
  onOpen: () => void;
  // 「地図で見る」。
  onViewOnMap: () => void;
};

// 拾った Drop の 1 行（D2、デザインキャンバス「D2 拾ったDrop」）。押すと B4。
// 右端に「地図で見る」、その左に O2 ボタン（25m 以内のときだけ。D1 と同じ形）。O2 の理由の文は行の下に出す。
// 見出しの下は、表示名を先頭に、寿命が短い順は「残り・距離」、近い順は「距離・残り」。
// 寿命が尽きたら、薄くしてからたたむ（0.4 秒）。
export function PickedRow({
  item,
  now,
  distance,
  distanceFirst,
  showO2,
  o2,
  onOpen,
  onViewOnMap,
}: Props) {
  const titleId = useId();
  const o2ReasonId = useId();
  const sender = useO2Sender({ ...o2, dropId: item.id, near: showO2 });
  const expiresAt = Date.parse(item.expires_at);
  const label = previewLabel(item.preview);

  return (
    <motion.li
      exit={{ opacity: 0, height: 0 }}
      transition={{ duration: ROW_EXPIRE_S }}
      className="overflow-hidden border-b border-divider"
    >
      <div className="flex flex-col gap-1 px-4 py-3">
        <div className="flex items-center gap-2">
          <button
            type="button"
            onClick={onOpen}
            className="grid min-w-0 flex-1 cursor-pointer grid-cols-[32px_minmax(0,1fr)] items-start gap-3 bg-transparent p-0 text-left focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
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
                name={item.display_name}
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
          {showO2 && (
            <O2SendButton sender={sender} reasonId={o2ReasonId} size="small" />
          )}
          <button
            type="button"
            aria-label="地図で見る"
            aria-describedby={titleId}
            onClick={onViewOnMap}
            className="inline-flex size-11 shrink-0 cursor-pointer items-center justify-center bg-transparent text-primary focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
          >
            <MapPinIcon />
          </button>
        </div>
        {showO2 && (
          <O2Reason
            sender={sender}
            id={o2ReasonId}
            className="m-0 pl-11 text-xs text-ink-sub"
          />
        )}
      </div>
    </motion.li>
  );
}
