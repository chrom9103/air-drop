"use client";

import { useId } from "react";
import { joinClassNames } from "@/components/ui/class-names";
import type { AdminDrop } from "@/lib/api/generated/models";
import { dropBadge } from "@/lib/admin/view";

// 管理画面（F1）の小さな部品。デザインキャンバス「F1 案A」FA・FAm1〜3。

// Drop の状態の札（表示中・非表示・非表示（自動））。
export function DropBadge({ drop }: { drop: AdminDrop }) {
  const badge = dropBadge(drop);
  return (
    <span
      className={joinClassNames(
        "flex-none rounded-[10px] px-2 py-0.5 text-xs font-bold whitespace-nowrap",
        badge.tone === "warning"
          ? "bg-warning-bg text-warning"
          : "bg-placeholder text-ink",
      )}
    >
      {badge.label}
    </span>
  );
}

// ロゴ（しずくの線。設定のカードと同じ形）。画面に 2 つ出ることがあるので、グラデーションの ID は useId で作る。
export function AdminLogo({ className }: { className?: string }) {
  const id = useId();
  return (
    <svg viewBox="0 0 120 120" aria-hidden="true" className={className}>
      <defs>
        <linearGradient id={id} x1="0.2" y1="0" x2="0.8" y2="1">
          <stop offset="0" stopColor="var(--color-drop)" />
          <stop offset="1" stopColor="var(--color-accent)" />
        </linearGradient>
      </defs>
      <path
        d="M60 10 C60 10 30 46 30 68 A30 30 0 0 0 90 68 C90 46 60 10 60 10 Z"
        fill="none"
        stroke={`url(#${id})`}
        strokeWidth="10"
        strokeLinejoin="round"
      />
    </svg>
  );
}

export const FOCUS_RING =
  "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary";
