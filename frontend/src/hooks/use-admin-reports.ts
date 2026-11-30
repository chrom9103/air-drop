"use client";

import { useCallback, useEffect, useState } from "react";
import { getErrorMessage } from "@/lib/api/error-messages";
import { type AdminReportItem, fetchReports } from "@/lib/admin/api";
import { type ReportTab, tabStatus } from "@/lib/admin/view";

export type AdminReportsState = {
  // 最後に読めた一覧。まだ一度も読めていなければ null。
  items: AdminReportItem[] | null;
  // 最後に読めた時刻（ミリ秒）。
  loadedAt: number | null;
  // 読んでいる途中か（読み直している間も、前の一覧を出したままにする）。
  loading: boolean;
  // 読めなかったときの文言。
  error: string | null;
};

export type AdminReportsControls = AdminReportsState & {
  reload: () => void;
  // 操作のあとに、読み直さずに一覧を書き換える（行を外す・数を減らす）。
  updateItems: (
    update: (items: AdminReportItem[]) => AdminReportItem[],
  ) => void;
};

// 通報の一覧（GET /v1/admin/reports）を、選んでいるタブの状態で読む。
// タブを変えたら前の一覧を捨てて読み直す。reload では前の一覧を出したまま読み直す。
// 401・403（運営でなくなった・ログインが切れた）は onLeave を呼ぶ（アプリの地図へ戻す）。
export function useAdminReports(
  tab: ReportTab,
  onLeave: () => void,
): AdminReportsControls {
  const [state, setState] = useState<AdminReportsState>({
    items: null,
    loadedAt: null,
    loading: true,
    error: null,
  });
  const [loadedTab, setLoadedTab] = useState(tab);
  // 読み直すたびに増やす。useEffect がこれを見て、もう一度読む。
  const [loadCount, setLoadCount] = useState(0);

  // タブを変えたら、前のタブの一覧は出さない。
  if (loadedTab !== tab) {
    setLoadedTab(tab);
    setState({ items: null, loadedAt: null, loading: true, error: null });
  }

  useEffect(() => {
    const controller = new AbortController();
    void fetchReports(tabStatus(tab), controller.signal).then((r) => {
      if (controller.signal.aborted) return;
      if (r.ok) {
        setState({
          items: r.items,
          loadedAt: Date.now(),
          loading: false,
          error: null,
        });
        return;
      }
      if (r.code === "unauthorized" || r.code === "forbidden") {
        onLeave();
        return;
      }
      setState((s) => ({
        ...s,
        loading: false,
        error: getErrorMessage(r.code),
      }));
    });
    return () => controller.abort();
  }, [tab, onLeave, loadCount]);

  const reload = useCallback(() => {
    setState((s) => ({ ...s, loading: true, error: null }));
    setLoadCount((n) => n + 1);
  }, []);

  const updateItems = useCallback(
    (update: (items: AdminReportItem[]) => AdminReportItem[]) => {
      setState((s) =>
        s.items === null ? s : { ...s, items: update(s.items) },
      );
    },
    [],
  );

  return { ...state, reload, updateItems };
}
