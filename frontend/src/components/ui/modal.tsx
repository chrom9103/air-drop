"use client";

import {
  type KeyboardEvent,
  type ReactNode,
  type SyntheticEvent,
  useEffect,
  useId,
  useRef,
} from "react";

type ModalProps = {
  open: boolean;
  // Esc や Android の戻るボタンなどで閉じようとしたときに呼ぶ。開閉の状態は呼び出し側（クエリ）で持つ。
  onClose: () => void;
  title: ReactNode;
  description?: ReactNode;
  // ボタン。縦に並べ、主な操作を上、やめるを下に置く（visual-design.md 2.5）。
  // 開くと最初のボタンにフォーカスが移るので、削除など取り消せない操作では「やめる」に autoFocus を付ける。
  children?: ReactNode;
};

// 削除の確認などのモーダル（visual-design.md 2.4）。
// ネイティブの <dialog> を showModal() で開き、フォーカスの閉じ込めと Esc はブラウザに任せる。
// 画面の下に浮かせ（端から 16px、角丸 20px）、地図には幕を敷く。線は付けない。
export function Modal({
  open,
  onClose,
  title,
  description,
  children,
}: ModalProps) {
  const ref = useRef<HTMLDialogElement>(null);
  const titleId = useId();
  const descriptionId = useId();

  useEffect(() => {
    const dialog = ref.current;
    if (!dialog) return;
    if (open && !dialog.open) dialog.showModal();
    if (!open && dialog.open) dialog.close();
  }, [open]);

  // Esc ではブラウザが勝手に閉じるので止め、閉じるかは呼び出し側に任せる。
  function handleCancel(e: SyntheticEvent<HTMLDialogElement>) {
    e.preventDefault();
    onClose();
  }

  // Esc のキーを、モーダルを置いた部品（シートなど）に伝えない。伝えると、モーダルと一緒に下のシートまで閉じる。
  // 既定の動きは止めないので、cancel は届き、handleCancel で閉じる。
  function handleKeyDown(e: KeyboardEvent<HTMLDialogElement>) {
    if (e.key === "Escape") e.stopPropagation();
  }

  return (
    <dialog
      ref={ref}
      aria-labelledby={titleId}
      aria-describedby={description ? descriptionId : undefined}
      onCancel={handleCancel}
      onKeyDown={handleKeyDown}
      className="fixed inset-x-0 top-auto bottom-[max(16px,env(safe-area-inset-bottom))] m-0 mx-auto w-[calc(100%-32px)] max-w-md rounded-panel bg-white p-6 text-ink shadow-modal backdrop:bg-scrim"
    >
      {open && (
        <div className="flex flex-col gap-5">
          <div className="flex flex-col gap-2">
            <h2 id={titleId} className="m-0 text-lg font-bold">
              {title}
            </h2>
            {description && (
              <p
                id={descriptionId}
                className="m-0 text-sm leading-[1.7] text-ink-sub"
              >
                {description}
              </p>
            )}
          </div>
          <div className="flex flex-col gap-2.5">{children}</div>
        </div>
      )}
    </dialog>
  );
}
