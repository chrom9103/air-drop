"use client";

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
  selectedId: number | null;
  onSelect: (id: number) => void;
};

// PC の通報の表（FA）。1 件 = 1 行で、API の並び（新しい順）のまま出す。
// 行を選ぶと、右の詳細パネルに中身が出る。行の頭の日時をボタンにして、キーボードでも選べるようにする。
export function ReportTable({ items, selectedId, onSelect }: Props) {
  return (
    <table className="w-full border-collapse text-[13px]">
      <thead>
        <tr className="bg-muted text-left text-ink-sub">
          <th scope="col" className="px-3.5 py-2.5 font-bold whitespace-nowrap">
            通報日時
          </th>
          <th scope="col" className="px-3.5 py-2.5 font-bold">
            理由・補足
          </th>
          <th scope="col" className="px-3.5 py-2.5 font-bold">
            Drop
          </th>
          <th scope="col" className="px-3.5 py-2.5 font-bold whitespace-nowrap">
            状態
          </th>
          <th
            scope="col"
            className="px-3.5 py-2.5 text-right font-bold whitespace-nowrap"
          >
            未対応
          </th>
        </tr>
      </thead>
      <tbody>
        {items.map((item) => {
          const selected = item.id === selectedId;
          return (
            <tr
              key={item.id}
              onClick={() => onSelect(item.id)}
              className={joinClassNames(
                "cursor-pointer border-t border-divider align-top",
                selected
                  ? "bg-selected shadow-[inset_3px_0_0_var(--color-primary)]"
                  : "hover:bg-muted",
              )}
            >
              <td className="px-3.5 py-3 whitespace-nowrap tabular-nums">
                <button
                  type="button"
                  onClick={(e) => {
                    e.stopPropagation();
                    onSelect(item.id);
                  }}
                  aria-label={`${formatReportedAt(item.created_at)} の通報を開く`}
                  aria-current={selected ? "true" : undefined}
                  className={joinClassNames(
                    "cursor-pointer border-0 bg-transparent p-0 text-left text-inherit",
                    FOCUS_RING,
                  )}
                >
                  {formatReportedAt(item.created_at)}
                </button>
              </td>
              <td className="px-3.5 py-3">
                <strong>{reasonLabel(item.reason)}</strong>
                <div className="break-words text-ink-sub">
                  {detailLabel(item.detail)}
                </div>
              </td>
              <td className="max-w-[240px] px-3.5 py-3">
                <div className="truncate">{item.drop.display_name}</div>
                <div className="truncate text-ink-sub">
                  {dropSummary(item.drop)}
                </div>
              </td>
              <td className="px-3.5 py-3">
                <DropBadge drop={item.drop} />
              </td>
              <td className="px-3.5 py-3 text-right font-bold tabular-nums">
                {item.drop.report_count}
              </td>
            </tr>
          );
        })}
      </tbody>
    </table>
  );
}
