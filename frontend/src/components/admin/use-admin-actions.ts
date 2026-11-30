"use client";

import { useCallback, useState } from "react";
import type { AdminReportsControls } from "@/hooks/use-admin-reports";
import type { AdminReportItem } from "@/lib/admin/api";
import {
  type AdminAction,
  actionFailure,
  doneMessage,
  removeFromList,
  type RemoveScope,
  runAdminAction,
  successScope,
} from "@/lib/admin/actions";

export type AdminActionsControls = {
  // Drop ごとの、送っている操作。
  busyOf: (dropId: string) => AdminAction | null;
  // Drop ごとの、送れなかったときの文言。
  errorOf: (dropId: string) => string | null;
  run: (action: AdminAction, item: AdminReportItem) => Promise<void>;
};

type Options = {
  reports: AdminReportsControls;
  // できた・行を外したときの知らせ。
  notify: (message: string) => void;
  onLeave: () => void;
  // 操作を終えたあと（成功・失敗とも）に呼ぶ。removedIds は一覧から外した通報の ID。
  onSettled: (removedIds: ReadonlySet<number>) => void;
};

function without<T>(record: Record<string, T>, key: string) {
  const next = { ...record };
  delete next[key];
  return next;
}

// 非表示にする・問題なし・このDropを削除を送り、結果に応じて一覧を書き換える（FS）。
// 送っている間は、その Drop の 3 つの操作を止める。ほかの行は触れる。
export function useAdminActions({
  reports,
  notify,
  onLeave,
  onSettled,
}: Options): AdminActionsControls {
  const [busy, setBusy] = useState<Record<string, AdminAction>>({});
  const [errors, setErrors] = useState<Record<string, string>>({});
  const { items, updateItems, reload } = reports;

  const run = useCallback(
    async (action: AdminAction, item: AdminReportItem) => {
      const dropId = item.drop.id;
      setBusy((b) => ({ ...b, [dropId]: action }));
      setErrors((e) => without(e, dropId));

      const outcome = await runAdminAction(action, item);
      setBusy((b) => without(b, dropId));

      const remove = (scope: RemoveScope) => {
        const before = items ?? [];
        const after = new Set(
          removeFromList(before, item, scope).map((i) => i.id),
        );
        updateItems((current) => removeFromList(current, item, scope));
        return new Set(before.map((i) => i.id).filter((id) => !after.has(id)));
      };

      if (outcome.ok) {
        const removed = remove(successScope(action, item));
        notify(doneMessage(action));
        onSettled(removed);
        return;
      }
      const failure = actionFailure(outcome.code);
      if (failure.kind === "leave") {
        onLeave();
        return;
      }
      if (failure.kind === "removed") {
        const removed = remove(failure.scope);
        notify(failure.message);
        if (failure.reload) reload();
        onSettled(removed);
        return;
      }
      setErrors((e) => ({ ...e, [dropId]: failure.message }));
      onSettled(new Set());
    },
    [items, updateItems, reload, notify, onLeave, onSettled],
  );

  return {
    busyOf: (dropId) => busy[dropId] ?? null,
    errorOf: (dropId) => errors[dropId] ?? null,
    run,
  };
}
