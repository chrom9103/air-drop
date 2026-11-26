"use client";

import { Button } from "@/components/ui/button";
import { Modal } from "@/components/ui/modal";
import { type DropListItem, previewLabel } from "@/lib/drop/mine";

type Props = {
  open: boolean;
  // 削除を確かめている行。
  target: DropListItem | null;
  onCancel: () => void;
  onDelete: () => void;
};

// 削除の確かめ（?confirm=delete、デザインキャンバス「D1 削除の確かめ」）。取り消せないので「やめる」にフォーカスを置く。
// 「拾った人の一覧からも消えます」は、lists.md の未決事項が決まるまで書かない。
export function DeleteConfirm({ open, target, onCancel, onDelete }: Props) {
  return (
    <Modal
      open={open}
      onClose={onCancel}
      title="このDropを削除しますか？"
      description={
        <>
          {target && (
            <span className="mb-2 block truncate rounded-[10px] bg-placeholder px-3 py-2.5 text-[13px] leading-[1.6] text-ink">
              {previewLabel(target.preview).text}
            </span>
          )}
          削除すると元に戻せません。
        </>
      }
    >
      <Button variant="danger" className="w-full" onClick={onDelete}>
        削除する
      </Button>
      <Button
        variant="secondary"
        className="w-full"
        autoFocus
        onClick={onCancel}
      >
        やめる
      </Button>
    </Modal>
  );
}
