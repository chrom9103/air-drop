"use client";

import { AnimatePresence, MotionConfig, motion } from "motion/react";
import {
  type KeyboardEvent,
  type ReactNode,
  useEffect,
  useId,
  useRef,
} from "react";
import { joinClassNames } from "./class-names";
import { CloseButton } from "./close-button";

type SheetProps = {
  open: boolean;
  // 閉じるボタン・Esc で呼ぶ。開閉の状態は呼び出し側（クエリ）で持つ。
  onClose: () => void;
  title: ReactNode;
  // 見出しの下の補助の文（残り寿命など）。
  description?: ReactNode;
  // 見出しの代わりに出すもの（一覧のタブなど）。渡すと title は読み上げ用の名前にだけ使う。
  header?: ReactNode;
  // 画面の上 56px だけ地図を残して、高さを固定する（一覧。デザインキャンバス「D1 自分のDrop」）。
  // 中身の量で高さが変わらないので、読み込み中から読めた後に変わってもシートが跳ねない。
  tall?: boolean;
  children?: ReactNode;
};

// 地図の上に重ねるシート（visual-design.md 2.4）。
// 不透明の白で、上端に線と弱い影を付ける。幕は敷かず、地図は触れるまま（非モーダル）。
// 出入りは下からのスライド（簡易版）。動きを減らす設定のときは動かさない。
export function Sheet({
  open,
  onClose,
  title,
  description,
  header,
  tall,
  children,
}: SheetProps) {
  return (
    <MotionConfig reducedMotion="user">
      <AnimatePresence>
        {open && (
          <SheetPanel
            key="sheet"
            onClose={onClose}
            title={title}
            description={description}
            header={header}
            tall={tall}
          >
            {children}
          </SheetPanel>
        )}
      </AnimatePresence>
    </MotionConfig>
  );
}

function SheetPanel({
  onClose,
  title,
  description,
  header,
  tall,
  children,
}: Omit<SheetProps, "open">) {
  const titleId = useId();
  const descriptionId = useId();
  const ref = useRef<HTMLElement>(null);

  // 開いたら、キーボードや読み上げの位置をシートへ移す。
  useEffect(() => {
    ref.current?.focus();
  }, []);

  // シートが重なっているときに下のシートまで閉じないよう、Esc はシートの中にフォーカスがあるときだけ受ける。
  function handleKeyDown(e: KeyboardEvent<HTMLElement>) {
    if (e.key === "Escape") {
      e.stopPropagation();
      onClose();
    }
  }

  return (
    <motion.section
      ref={ref}
      role="dialog"
      aria-modal="false"
      aria-labelledby={titleId}
      aria-describedby={description ? descriptionId : undefined}
      tabIndex={-1}
      onKeyDown={handleKeyDown}
      initial={{ y: "100%" }}
      animate={{ y: 0 }}
      exit={{ y: "100%" }}
      transition={{ type: "tween", ease: "easeOut", duration: 0.25 }}
      className={joinClassNames(
        "fixed inset-x-0 bottom-0 z-10 mx-auto flex w-full max-w-lg flex-col rounded-t-panel border-t border-line bg-white shadow-sheet outline-none",
        tall
          ? "h-[calc(100dvh-max(56px,env(safe-area-inset-top)))]"
          : "max-h-[85dvh]",
      )}
    >
      <div className="flex justify-center pt-3 pb-1" aria-hidden="true">
        <div className="h-1 w-9 rounded-full bg-handle" />
      </div>
      <div className="flex items-start justify-between gap-3 px-4">
        {header && (
          <h2 id={titleId} className="sr-only">
            {title}
          </h2>
        )}
        <div
          className={joinClassNames(
            "flex min-w-0 flex-col gap-0.5",
            header ? "flex-1" : "pt-1",
          )}
        >
          {header ?? (
            <h2 id={titleId} className="m-0 text-base font-bold">
              {title}
            </h2>
          )}
          {description && (
            <p id={descriptionId} className="m-0 text-[13px] text-ink-sub">
              {description}
            </p>
          )}
        </div>
        <CloseButton onClick={onClose} className="-mr-2" />
      </div>
      {/* 高さを固定したシートでは、中身を下端まで広げる（D3 のアカウント削除を下に離して置くため）。 */}
      <div
        className={joinClassNames(
          "flex flex-col gap-4 overflow-y-auto px-4 pt-4 pb-[max(24px,env(safe-area-inset-bottom))]",
          tall && "flex-1",
        )}
      >
        {children}
      </div>
    </motion.section>
  );
}
