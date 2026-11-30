"use client";

import { joinClassNames } from "@/components/ui/class-names";
import type { AdminReportItem } from "@/lib/admin/api";
import {
  detailLabel,
  formatReportedAt,
  reasonLabel,
  type ReportTab,
} from "@/lib/admin/view";
import { AdminDropMedia } from "./admin-drop-media";
import { DropBadge } from "./parts";

type Props = {
  item: AdminReportItem;
  // 同じDropへの通報（いまの一覧にあるもの。選んでいる通報を含む）。
  related: AdminReportItem[];
  tab: ReportTab;
  onMediaError: () => void;
};

// 選んだ通報の詳細（PC の右パネル FA・スマホの詳細 FAm2・FAm3 で共通）。
// Drop の中身と、同じDropへの通報をまとめて出し、選んでいる 1 件を色で示す。
// 残り寿命は一覧の API が返さないので出さない。操作（非表示・問題なし・削除）は FE-20 の 2 本目の PR で足す。
export function ReportDetail({ item, related, tab, onMediaError }: Props) {
  const { drop } = item;
  return (
    <div className="flex min-w-0 flex-col gap-3.5">
      <div className="flex items-center justify-between gap-2">
        <div className="flex min-w-0 flex-col">
          <strong className="truncate text-base">{drop.display_name}</strong>
          <span className="text-xs text-ink-sub">
            未対応の通報 {drop.report_count}件
          </span>
        </div>
        <DropBadge drop={drop} />
      </div>
      <AdminDropMedia drop={drop} onMediaError={onMediaError} />
      <section
        aria-label="このDropへの通報"
        className="rounded-xl border border-divider bg-white px-3.5 py-1"
      >
        <h2 className="m-0 pt-2.5 pb-2 text-xs font-bold text-ink-sub">
          {tab === "open"
            ? `このDropへの未対応の通報（${related.length}件）`
            : `このDropへの通報（この一覧の${related.length}件）`}
        </h2>
        <ul className="m-0 list-none p-0">
          {related.map((r) => {
            const selected = r.id === item.id;
            return (
              <li
                key={r.id}
                aria-current={selected ? "true" : undefined}
                className={joinClassNames(
                  "flex flex-col gap-0.5 border-t border-divider py-2.5",
                  selected &&
                    "-mx-3.5 bg-selected px-3.5 shadow-[inset_3px_0_0_var(--color-primary)]",
                )}
              >
                {selected && (
                  <span className="text-xs font-bold text-primary">
                    選んでいる通報
                  </span>
                )}
                <div className="flex justify-between gap-2 text-[13px]">
                  <strong className="min-w-0">{reasonLabel(r.reason)}</strong>
                  <span className="whitespace-nowrap text-ink-sub tabular-nums">
                    {formatReportedAt(r.created_at)}
                  </span>
                </div>
                <span className="text-[13px] break-words text-ink-sub">
                  {detailLabel(r.detail)}
                </span>
              </li>
            );
          })}
        </ul>
      </section>
    </div>
  );
}
