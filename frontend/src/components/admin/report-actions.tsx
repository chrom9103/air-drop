"use client";

import { joinClassNames } from "@/components/ui/class-names";
import type { AdminReportItem } from "@/lib/admin/api";
import { FOCUS_RING } from "./parts";
import {
  type AdminAction,
  actionLabel,
  autoHiddenMessage,
  busyLabel,
  isAutoHidden,
} from "@/lib/admin/actions";

type Props = {
  item: AdminReportItem;
  // 非表示・問題なしを選べるか（未対応のタブだけ。ほかのタブの通報は対応済みか、状態が分からない）。
  canResolve: boolean;
  // この Drop に送っている操作。送っている間は 3 つとも押せない。
  busy: AdminAction | null;
  // 送れなかったときの文言。
  error: string | null;
  onAction: (action: AdminAction) => void;
};

// 詳細の下の操作（FA・FAm2・FAm3）。左に「問題なし」（白）、右に主の「非表示にする」、
// その下の中央に赤い文字の「このDropを削除」。自動で非表示のときは、黄色の帯で理由を書く。
export function ReportActions({
  item,
  canResolve,
  busy,
  error,
  onAction,
}: Props) {
  const { drop } = item;
  const label = (action: AdminAction) =>
    busy === action ? busyLabel(action) : actionLabel(action, drop);
  // 押せないときの見た目は visual-design.md 2.6 と同じ（不透明度 40%）。
  const pill = joinClassNames(
    "h-12 cursor-pointer rounded-button px-2 text-[15px] font-bold disabled:cursor-default disabled:opacity-40 min-[960px]:h-11 min-[960px]:text-sm",
    FOCUS_RING,
  );

  return (
    <div className="flex flex-col gap-1.5">
      {canResolve && isAutoHidden(drop) && (
        <p className="m-0 mb-1 rounded-[10px] bg-warning-bg px-3 py-2 text-[13px] leading-[1.6] text-warning">
          {autoHiddenMessage(drop)}
        </p>
      )}
      {error && (
        <p role="alert" className="m-0 mb-1 text-[13px] text-error">
          {error}
        </p>
      )}
      {canResolve ? (
        <div className="grid grid-cols-2 gap-2.5 min-[960px]:gap-2">
          <button
            type="button"
            className={joinClassNames(
              pill,
              "border border-line bg-white text-ink",
            )}
            disabled={busy !== null}
            onClick={() => onAction("dismiss")}
          >
            {label("dismiss")}
          </button>
          <button
            type="button"
            className={joinClassNames(pill, "border-0 bg-primary text-white")}
            disabled={busy !== null}
            onClick={() => onAction("hide")}
          >
            {label("hide")}
          </button>
        </div>
      ) : (
        <p className="m-0 text-center text-xs text-ink-sub">
          非表示・問題なしは「未対応」のタブで選べます
        </p>
      )}
      <button
        type="button"
        className={joinClassNames(
          "h-11 cursor-pointer self-center border-0 bg-transparent px-3 text-sm font-bold text-error disabled:cursor-default disabled:opacity-40 min-[960px]:text-[13px]",
          FOCUS_RING,
        )}
        disabled={busy !== null}
        onClick={() => onAction("delete")}
      >
        {label("delete")}
      </button>
    </div>
  );
}
