"use client";

import { type KeyboardEvent, useEffect, useId, useRef, useState } from "react";
import { joinClassNames } from "@/components/ui/class-names";
import { CheckIcon, SortIcon } from "@/components/ui/icons";
import { type ListSort, SORT_LABELS } from "@/lib/drop/list-sort";

const SORTS: readonly ListSort[] = ["expiry", "near"];

type Props = {
  sort: ListSort;
  // 選んだ。いまと同じ「近い順」を選び直したときも呼ぶ（並べ直すため）。
  onSelect: (sort: ListSort) => void;
  // 現在地が分からず、近い順を選べない。
  nearDisabled: boolean;
  // 読み込み中など、ボタンごと押せない。
  disabled?: boolean;
};

// 並び替え（デザインキャンバス「D2 拾ったDrop：近い順（並び替えを開いたところ）」）。
// 長さの違う 3 本線のアイコン（44px）だけを置き、押すと文字のメニューを出す。選んでいる方にチェックを付け、選ぶと閉じる。
// メニューの外を押す・もう一度アイコンを押す・Esc で閉じる。
export function SortMenu({ sort, onSelect, nearDisabled, disabled }: Props) {
  const [open, setOpen] = useState(false);
  const menuId = useId();
  const reasonId = useId();
  const rootRef = useRef<HTMLDivElement>(null);
  const buttonRef = useRef<HTMLButtonElement>(null);
  const itemRefs = useRef<(HTMLButtonElement | null)[]>([]);

  // 外を押したら閉じる。開いたときのフォーカスは、選んでいる方の autoFocus で移す。
  useEffect(() => {
    if (!open) return;
    function onPointerDown(e: PointerEvent) {
      if (!rootRef.current?.contains(e.target as Node)) setOpen(false);
    }
    document.addEventListener("pointerdown", onPointerDown);
    return () => document.removeEventListener("pointerdown", onPointerDown);
  }, [open]);

  function close() {
    setOpen(false);
    buttonRef.current?.focus();
  }

  // Esc で閉じる（シートまで閉じないよう、ここで止める）。上下の矢印で項目を移る。
  function handleKeyDown(e: KeyboardEvent<HTMLDivElement>) {
    if (e.key === "Escape") {
      e.stopPropagation();
      close();
      return;
    }
    if (e.key !== "ArrowDown" && e.key !== "ArrowUp") return;
    e.preventDefault();
    const current = itemRefs.current.indexOf(
      document.activeElement as HTMLButtonElement,
    );
    const step = e.key === "ArrowDown" ? 1 : -1;
    const next = (current + step + SORTS.length) % SORTS.length;
    itemRefs.current[next]?.focus();
  }

  return (
    <div ref={rootRef} className="relative -mr-2">
      <button
        ref={buttonRef}
        type="button"
        aria-label={`並び替え（いまは${SORT_LABELS[sort]}）`}
        aria-haspopup="menu"
        aria-expanded={open}
        aria-controls={open ? menuId : undefined}
        disabled={disabled}
        onClick={() => setOpen((o) => !o)}
        className={joinClassNames(
          "inline-flex size-11 cursor-pointer items-center justify-center rounded-full text-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary disabled:cursor-default disabled:opacity-40",
          open ? "bg-placeholder" : "bg-transparent",
        )}
      >
        <SortIcon />
      </button>
      {open && (
        <div
          id={menuId}
          role="menu"
          aria-label="並び替え"
          onKeyDown={handleKeyDown}
          className="absolute top-12 right-0 z-10 flex w-54 flex-col rounded-xl border border-line bg-white p-1.5 shadow-modal"
        >
          {SORTS.map((s, i) => {
            const checked = s === sort;
            const unavailable = s === "near" && nearDisabled;
            return (
              <button
                key={s}
                ref={(el) => {
                  itemRefs.current[i] = el;
                }}
                type="button"
                role="menuitemradio"
                aria-checked={checked}
                autoFocus={checked}
                aria-disabled={unavailable || undefined}
                aria-describedby={unavailable ? reasonId : undefined}
                onClick={() => {
                  if (unavailable) return;
                  onSelect(s);
                  close();
                }}
                className={joinClassNames(
                  "flex h-11 cursor-pointer items-center gap-2.5 rounded-lg px-2.5 text-left text-sm focus-visible:outline-2 focus-visible:outline-offset-[-2px] focus-visible:outline-primary",
                  checked
                    ? "bg-primary/12 font-bold text-primary"
                    : "bg-transparent text-ink",
                  unavailable && "cursor-default opacity-40",
                )}
              >
                <span className="inline-flex w-4 shrink-0">
                  {checked && <CheckIcon size={16} />}
                </span>
                {SORT_LABELS[s]}
              </button>
            );
          })}
          {nearDisabled && (
            <p
              id={reasonId}
              className="m-0 px-2.5 pt-1 pb-1.5 text-xs text-ink-sub"
            >
              現在地が分からないため選べません
            </p>
          )}
        </div>
      )}
    </div>
  );
}
