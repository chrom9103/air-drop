"use client";

import type { ReactNode } from "react";
import { Sheet } from "@/components/ui/sheet";
import { joinClassNames } from "@/components/ui/class-names";
import type { SheetName } from "@/lib/overlay/query";

export type ListTab = { sheet: SheetName; label: string };

// 一覧のタブ（デザインキャンバス「D1 自分のDrop」）。D1 と D2 は 1 つのシートのタブで切り替える。
// 並びはデザインどおり「拾ったDrop」（D2、?sheet=picked）「自分のDrop」（D1、?sheet=mine）。
// タブが 1 つだけのときは、タブを出さずに見出しにする。
export const LIST_TABS = [
  { sheet: "picked", label: "拾ったDrop" },
  { sheet: "mine", label: "自分のDrop" },
] as const satisfies readonly ListTab[];

type Props = {
  open: boolean;
  current: SheetName;
  // タブを押した。履歴を積まずに切り替える（呼び出し側で returnToSheet を使う）。
  onSelect: (sheet: SheetName) => void;
  onClose: () => void;
  children: ReactNode;
};

// 一覧（D1・D2）のシート。地図の上 56px だけを残して、高さを固定する。
export function ListSheet({
  open,
  current,
  onSelect,
  onClose,
  children,
}: Props) {
  const label = LIST_TABS.find((tab) => tab.sheet === current)?.label ?? "一覧";
  return (
    <Sheet
      open={open}
      onClose={onClose}
      title={label}
      tall
      header={
        LIST_TABS.length > 1 ? (
          <ListTabs current={current} onSelect={onSelect} />
        ) : undefined
      }
    >
      {children}
    </Sheet>
  );
}

function ListTabs({ current, onSelect }: Pick<Props, "current" | "onSelect">) {
  return (
    <div
      role="tablist"
      aria-label="一覧"
      className="grid grid-cols-2 rounded-[22px] bg-placeholder p-1"
    >
      {LIST_TABS.map((tab) => {
        const selected = tab.sheet === current;
        return (
          <button
            key={tab.sheet}
            type="button"
            role="tab"
            aria-selected={selected}
            onClick={() => {
              if (!selected) onSelect(tab.sheet);
            }}
            className={joinClassNames(
              "h-9 cursor-pointer rounded-[18px] text-sm focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary",
              selected
                ? "bg-white font-bold text-ink shadow-float"
                : "bg-transparent font-medium text-ink-sub",
            )}
          >
            {tab.label}
          </button>
        );
      })}
    </div>
  );
}
