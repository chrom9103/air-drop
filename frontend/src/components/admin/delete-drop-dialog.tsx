"use client";

import { Button } from "@/components/ui/button";
import { Modal } from "@/components/ui/modal";
import type { AdminReportItem } from "@/lib/admin/api";
import { deleteTargetLabel } from "@/lib/admin/actions";

type Props = {
  open: boolean;
  // 削除を確かめている通報（その Drop を消す）。
  target: AdminReportItem | null;
  // 削除している途中か。途中は閉じられない。
  busy: boolean;
  onCancel: () => void;
  onDelete: () => void;
};

// Drop の削除の確かめ（?confirm=delete、デザインキャンバス「F1 共通：削除の確かめ」FS）。
// 元に戻せないので「やめる」にフォーカスを置く。
export function DeleteDropDialog({
  open,
  target,
  busy,
  onCancel,
  onDelete,
}: Props) {
  return (
    <Modal
      open={open}
      onClose={() => {
        if (!busy) onCancel();
      }}
      title="このDropを削除しますか？"
      description={
        <>
          {target && (
            <span className="mb-2 block truncate rounded-[10px] bg-muted px-3 py-2.5 text-[13px] leading-[1.6] text-ink">
              {deleteTargetLabel(target.drop)}
            </span>
          )}
          写真と音声、このDropへの通報の記録も消えます。元に戻せません。投稿者には知らせません
        </>
      }
    >
      <Button
        variant="danger"
        className="w-full"
        disabled={busy}
        onClick={onDelete}
      >
        {busy ? "削除しています…" : "削除する"}
      </Button>
      <Button
        variant="secondary"
        className="w-full"
        autoFocus
        disabled={busy}
        onClick={onCancel}
      >
        やめる
      </Button>
    </Modal>
  );
}
