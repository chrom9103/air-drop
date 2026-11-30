"use client";

import { joinClassNames } from "@/components/ui/class-names";
import { REPORT_TABS, type ReportTab } from "@/lib/admin/view";
import { FOCUS_RING } from "./parts";

type Props = {
  tab: ReportTab;
  // 未対応の通報の数。未対応のタブで読めたときだけ出す。
  openCount: number | null;
  onChange: (tab: ReportTab) => void;
};

// 状態の切り替え（未対応・問題なし・非表示・すべて）。入りきらなければ横にスクロールする（FAm1）。
// 押すとすぐに一覧が替わるので、タブではなく押し下げたボタンの組として読み上げる。
export function ReportTabs({ tab, openCount, onChange }: Props) {
  return (
    <div className="max-w-full overflow-x-auto">
      <div
        role="group"
        aria-label="通報の状態"
        className="inline-flex rounded-[22px] bg-segment p-1"
      >
        {REPORT_TABS.map((t) => {
          const selected = t.tab === tab;
          return (
            <button
              key={t.tab}
              type="button"
              aria-pressed={selected}
              onClick={() => onChange(t.tab)}
              className={joinClassNames(
                "h-9 flex-none cursor-pointer rounded-[18px] border-0 px-3.5 text-[13px] whitespace-nowrap",
                FOCUS_RING,
                selected
                  ? "bg-white font-bold text-ink shadow-[0_1px_4px_rgb(27_34_51/0.1)]"
                  : "bg-transparent text-ink-sub",
              )}
            >
              {t.label}
              {selected && t.tab === "open" && openCount !== null && (
                <span className="ml-1 text-warning">{openCount}</span>
              )}
            </button>
          );
        })}
      </div>
    </div>
  );
}
