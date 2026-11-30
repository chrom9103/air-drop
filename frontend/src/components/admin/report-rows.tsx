"use client";

import { ChevronRightIcon } from "@/components/ui/icons";
import { joinClassNames } from "@/components/ui/class-names";
import type { AdminReportItem } from "@/lib/admin/api";
import {
  detailLabel,
  dropSummary,
  formatReportedAt,
  reasonLabel,
} from "@/lib/admin/view";
import { DropBadge, FOCUS_RING } from "./parts";

type Props = {
  items: AdminReportItem[];
  onSelect: (id: number) => void;
};

// スマホの通報の一覧（FAm1）。1 行に理由・補足・日時・Drop名と本文・未対応の数。
// 状態の札は右上。行全体を押すと詳細へ移る。
export function ReportRows({ items, onSelect }: Props) {
  return (
    <ul className="m-0 list-none border-b border-divider p-0">
      {items.map((item) => (
        <li key={item.id} className="border-t border-divider bg-white">
          <button
            type="button"
            onClick={() => onSelect(item.id)}
            className={joinClassNames(
              "flex min-h-11 w-full cursor-pointer items-center gap-3 border-0 bg-transparent px-4 py-3.5 text-left text-ink",
              FOCUS_RING,
            )}
          >
            <span className="flex min-w-0 flex-1 flex-col gap-1">
              <span className="flex items-center gap-2">
                <strong className="min-w-0 flex-1 truncate text-sm">
                  {reasonLabel(item.reason)}
                </strong>
                <DropBadge drop={item.drop} />
              </span>
              <span className="truncate text-[13px] text-ink-sub">
                {detailLabel(item.detail)}
              </span>
              <span className="truncate text-xs text-ink-sub">
                <span className="tabular-nums">
                  {formatReportedAt(item.created_at)}
                </span>
                ・{item.drop.display_name}「{dropSummary(item.drop)}」・未対応{" "}
                <strong className="text-ink">{item.drop.report_count}</strong>
              </span>
            </span>
            <ChevronRightIcon className="flex-none text-ink-sub" />
          </button>
        </li>
      ))}
    </ul>
  );
}
