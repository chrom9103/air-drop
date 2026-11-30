"use client";

import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import {
  type ReactNode,
  useCallback,
  useEffect,
  useRef,
  useState,
} from "react";
import { Button } from "@/components/ui/button";
import { joinClassNames } from "@/components/ui/class-names";
import { ChevronLeftIcon, MapIcon } from "@/components/ui/icons";
import { Notice } from "@/components/ui/notice";
import { Toast } from "@/components/ui/toast";
import {
  type AdminReportsControls,
  useAdminReports,
} from "@/hooks/use-admin-reports";
import { useTimedMessage } from "@/hooks/use-timed-message";
import type { AdminReportItem } from "@/lib/admin/api";
import type { AdminAction } from "@/lib/admin/actions";
import { ADMIN_NOTICE_MS, ADMIN_WIDE_MIN_WIDTH_PX } from "@/lib/admin/config";
import {
  DEFAULT_TAB,
  emptyMessage,
  formatLoadedAt,
  openCount,
  parseReportId,
  parseTab,
  type ReportTab,
  reportsOfSameDrop,
} from "@/lib/admin/view";
import { DeleteDropDialog } from "./delete-drop-dialog";
import { AdminLogo, FOCUS_RING } from "./parts";
import { ReportActions } from "./report-actions";
import { ReportDetail } from "./report-detail";
import { ReportRows } from "./report-rows";
import { ReportTable } from "./report-table";
import { ReportTabs } from "./report-tabs";
import { useAdminActions } from "./use-admin-actions";
import { usePullRefresh } from "./use-pull-refresh";

// 運営でない・ログインが切れたときは、アプリの地図へ戻す（ふつうは proxy が /admin に入る前に止める）。
function leaveAdmin() {
  window.location.replace("/");
}

// 削除の確かめ（モーダル）を開いているときのクエリ（?confirm=delete）。
const CONFIRM_DELETE = "delete";

function isWide(): boolean {
  return window.matchMedia(`(min-width: ${ADMIN_WIDE_MIN_WIDTH_PX}px)`).matches;
}

function adminUrl(
  tab: ReportTab,
  reportId: number | null,
  confirmDelete = false,
): string {
  const params = new URLSearchParams();
  if (tab !== DEFAULT_TAB) params.set("status", tab);
  if (reportId !== null) params.set("report", String(reportId));
  if (confirmDelete) params.set("confirm", CONFIRM_DELETE);
  const search = params.toString();
  return search ? `/admin?${search}` : "/admin";
}

// 管理画面（F1、docs/pages/admin/index.md。デザインキャンバス「F1 案A」）。
// 幅 960px 以上では表と右の詳細パネル（FA）、それより狭ければ一覧 → 詳細の 2 画面（FAm1〜3）。
// 状態のタブ（?status=）と選んでいる通報（?report=）は URL に持つ。スマホでは詳細を開くと履歴を積み、
// 戻るボタンで一覧に戻る。PC では選び直しても履歴を積まない。
// 操作（非表示にする・問題なし・このDropを削除）を終えたら、外した行が選んでいたものなら一覧に戻り、知らせを出す。
// 削除の確かめは ?confirm=delete で開き（戻るボタンで閉じる）、確かめる通報はメモリにだけ持つ
// （リロードではモーダルを開き直さない）。
// useSearchParams を使うので、呼び出し側を <Suspense> で包む。
export function AdminScreen() {
  const router = useRouter();
  const params = useSearchParams();
  const tab = parseTab(params.get("status"));
  const reportId = parseReportId(params.get("report"));
  const reports = useAdminReports(tab, leaveAdmin);
  // この画面の中で詳細を開いて履歴を積んだか（積んでいなければ、戻るときに履歴を戻らない）。
  const pushedDetail = useRef(false);
  // 削除を確かめている通報。
  const [deleteTarget, setDeleteTarget] = useState<AdminReportItem | null>(
    null,
  );
  const [notice, showNotice] = useTimedMessage(ADMIN_NOTICE_MS);
  const confirmInUrl = params.get("confirm") === CONFIRM_DELETE;

  const items = reports.items;
  const index = items?.findIndex((i) => i.id === reportId) ?? -1;
  const selected = items && index >= 0 ? items[index] : null;

  const selectReport = useCallback(
    (id: number) => {
      if (isWide()) {
        router.replace(adminUrl(tab, id), { scroll: false });
      } else {
        pushedDetail.current = true;
        router.push(adminUrl(tab, id), { scroll: false });
      }
    },
    [router, tab],
  );

  const backToList = useCallback(() => {
    if (pushedDetail.current) {
      pushedDetail.current = false;
      router.back();
    } else {
      router.replace(adminUrl(tab, null), { scroll: false });
    }
  }, [router, tab]);

  const changeTab = useCallback(
    (next: ReportTab) => {
      router.replace(adminUrl(next, null), { scroll: false });
    },
    [router],
  );

  // リロードや URL を直接開いたときに、確かめる通報が分からないモーダルのクエリを消す。
  useEffect(() => {
    if (confirmInUrl && deleteTarget === null) {
      router.replace(adminUrl(tab, reportId), { scroll: false });
    }
  }, [confirmInUrl, deleteTarget, router, tab, reportId]);

  // 操作を終えたら、モーダルを閉じ、外した行を選んでいたスマホでは詳細から一覧に戻る（履歴を戻る）。
  const handleSettled = useCallback((removedIds: ReadonlySet<number>) => {
    const search = new URLSearchParams(window.location.search);
    let steps = 0;
    if (search.get("confirm") === CONFIRM_DELETE) steps += 1;
    const current = parseReportId(search.get("report"));
    if (
      current !== null &&
      removedIds.has(current) &&
      !isWide() &&
      pushedDetail.current
    ) {
      pushedDetail.current = false;
      steps += 1;
    }
    // 確かめる通報（deleteTarget）は消さない。消すと、戻り終える前にクエリを消す処理（上の effect）が
    // 走って、履歴を二重に動かすため。モーダルは、クエリが消えるか行が外れると閉じる。
    if (steps > 0) window.history.go(-steps);
  }, []);

  const actions = useAdminActions({
    reports,
    notify: showNotice,
    onLeave: leaveAdmin,
    onSettled: handleSettled,
  });

  const handleAction = (action: AdminAction) => {
    if (!selected) return;
    if (action === "delete") {
      setDeleteTarget(selected);
      router.push(adminUrl(tab, selected.id, true), { scroll: false });
      return;
    }
    void actions.run(action, selected);
  };

  const deleteOpen =
    confirmInUrl && deleteTarget !== null && deleteTarget.id === selected?.id;
  const deleteBusy =
    deleteTarget !== null && actions.busyOf(deleteTarget.drop.id) === "delete";

  const count = openCount(tab, items);
  const loadedLabel =
    reports.loadedAt !== null ? formatLoadedAt(reports.loadedAt) : null;

  return (
    <div className="flex h-dvh flex-col bg-muted text-ink">
      {/* PC の上の帯（FA） */}
      <header className="hidden h-14 flex-none items-center justify-between border-b border-divider bg-white px-6 min-[960px]:flex">
        <div className="flex items-center gap-2.5">
          <AdminLogo className="h-[26px] w-[22px]" />
          <strong className="text-[15px]">AirDrop 管理</strong>
        </div>
        <Link
          href="/"
          className={joinClassNames(
            "text-[13px] font-bold text-primary",
            FOCUS_RING,
          )}
        >
          アプリに戻る
        </Link>
      </header>

      {/* スマホの上の帯（FAm1：一覧、FAm2・FAm3：詳細） */}
      {selected ? (
        <header className="flex h-14 flex-none items-center gap-1 border-b border-divider bg-white pr-4 pl-1 min-[960px]:hidden">
          <button
            type="button"
            onClick={backToList}
            aria-label="一覧に戻る"
            className={joinClassNames(
              "flex size-11 cursor-pointer items-center justify-center border-0 bg-transparent text-ink",
              FOCUS_RING,
            )}
          >
            <ChevronLeftIcon />
          </button>
          <h1 className="m-0 flex-1 text-base font-bold">通報の内容</h1>
          {items && (
            <span className="text-xs text-ink-sub tabular-nums">
              {index + 1} / {items.length}
            </span>
          )}
        </header>
      ) : (
        <header className="flex h-14 flex-none items-center justify-between border-b border-divider bg-white pr-1 pl-4 min-[960px]:hidden">
          <div className="flex items-center gap-2">
            <AdminLogo className="h-[22px] w-[18px]" />
            <h1 className="m-0 text-base font-bold">通報</h1>
          </div>
          <Link
            href="/"
            aria-label="アプリに戻る（地図）"
            title="アプリに戻る"
            className={joinClassNames(
              "flex size-11 items-center justify-center text-ink",
              FOCUS_RING,
            )}
          >
            <MapIcon />
          </Link>
        </header>
      )}

      {/* 状態の切り替え。スマホでは詳細を開いている間は出さない */}
      <div
        className={joinClassNames(
          "flex-none flex-col gap-2 px-4 pt-3 pb-2 min-[960px]:flex min-[960px]:flex-row min-[960px]:items-center min-[960px]:justify-between min-[960px]:px-6 min-[960px]:pt-5 min-[960px]:pb-3",
          selected ? "hidden" : "flex",
        )}
      >
        <div className="flex min-w-0 items-center gap-5">
          <h1 className="m-0 hidden text-[22px] font-bold min-[960px]:block">
            通報
          </h1>
          <ReportTabs tab={tab} openCount={count} onChange={changeTab} />
        </div>
        <div className="flex items-center justify-between gap-3 text-xs text-ink-sub">
          <span className="min-[960px]:hidden">新しい順</span>
          <span className="flex items-center gap-1">
            {loadedLabel && <span>{loadedLabel}</span>}
            {/* PC には引っぱる操作がないので、読み直すボタンを置く */}
            <Button
              variant="text"
              className="hidden h-9 px-2 min-[960px]:inline-flex"
              disabled={reports.loading}
              onClick={reports.reload}
            >
              読み込み直す
            </Button>
          </span>
        </div>
      </div>

      <div className="min-h-0 flex-1 min-[960px]:grid min-[960px]:grid-cols-[minmax(0,1fr)_440px] min-[960px]:gap-4 min-[960px]:px-6 min-[960px]:pb-6">
        <ListColumn
          reports={reports}
          tab={tab}
          hiddenOnNarrow={selected !== null}
          selectedId={selected?.id ?? null}
          onSelect={selectReport}
        />
        <aside
          aria-label="選んだ通報"
          className={joinClassNames(
            "h-full min-w-0 flex-col min-[960px]:flex min-[960px]:rounded-xl min-[960px]:border min-[960px]:border-divider min-[960px]:bg-white",
            selected ? "flex" : "hidden",
          )}
        >
          <div className="min-h-0 flex-1 overflow-y-auto p-4 min-[960px]:p-5">
            {selected && items ? (
              <ReportDetail
                key={selected.id}
                item={selected}
                related={reportsOfSameDrop(items, selected.drop.id)}
                tab={tab}
                onMediaError={reports.reload}
              />
            ) : (
              <p className="m-0 py-10 text-center text-[13px] text-ink-sub">
                通報を選ぶと、Dropの中身がここに出ます
              </p>
            )}
          </div>
          {selected && (
            // スマホでは画面の下に固定し、PC ではパネルの下に置く。
            <div className="flex-none border-t border-divider bg-white px-4 pt-3 pb-[max(16px,env(safe-area-inset-bottom))] min-[960px]:border-0 min-[960px]:px-5 min-[960px]:pt-0 min-[960px]:pb-5">
              <ReportActions
                item={selected}
                canResolve={tab === "open"}
                busy={actions.busyOf(selected.drop.id)}
                error={actions.errorOf(selected.drop.id)}
                onAction={handleAction}
              />
            </div>
          )}
        </aside>
      </div>
      <DeleteDropDialog
        open={deleteOpen}
        target={deleteTarget}
        busy={deleteBusy}
        onCancel={() => router.back()}
        onDelete={() => {
          if (deleteTarget) void actions.run("delete", deleteTarget);
        }}
      />
      <Toast message={notice} />
    </div>
  );
}

type ListColumnProps = {
  reports: AdminReportsControls;
  tab: ReportTab;
  // スマホで詳細を開いている間は、一覧を隠す。
  hiddenOnNarrow: boolean;
  selectedId: number | null;
  onSelect: (id: number) => void;
};

// 一覧の列。PC は表（FA）、スマホは行のリスト（FAm1）。スマホは先頭で下に引っぱると読み直す。
function ListColumn({
  reports,
  tab,
  hiddenOnNarrow,
  selectedId,
  onSelect,
}: ListColumnProps) {
  const scrollRef = useRef<HTMLDivElement>(null);
  const pull = usePullRefresh(
    scrollRef,
    reports.reload,
    !reports.loading && !hiddenOnNarrow,
  );
  const { items } = reports;

  let body: ReactNode;
  if (items === null) {
    body = reports.error ? (
      <ErrorState message={reports.error} onReload={reports.reload} />
    ) : (
      <p className="m-0 py-10 text-center text-[13px] text-ink-sub">
        読み込んでいます…
      </p>
    );
  } else if (items.length === 0) {
    body = (
      <>
        {reports.error && <ErrorNotice message={reports.error} />}
        <div className="flex flex-col items-center gap-2 px-4 py-10 text-center">
          <p className="m-0 text-sm font-bold">{emptyMessage(tab)}</p>
          <Button
            variant="secondary"
            className="h-11 px-5 text-sm"
            disabled={reports.loading}
            onClick={reports.reload}
          >
            読み込み直す
          </Button>
        </div>
      </>
    );
  } else {
    body = (
      <>
        {reports.error && <ErrorNotice message={reports.error} />}
        <div className="hidden min-[960px]:block">
          <ReportTable
            items={items}
            selectedId={selectedId}
            onSelect={onSelect}
          />
        </div>
        <div className="min-[960px]:hidden">
          <ReportRows items={items} onSelect={onSelect} />
        </div>
      </>
    );
  }

  return (
    <div
      ref={scrollRef}
      aria-busy={reports.loading}
      className={joinClassNames(
        "h-full overflow-y-auto overscroll-y-contain min-[960px]:block min-[960px]:rounded-xl min-[960px]:border min-[960px]:border-divider min-[960px]:bg-white",
        hiddenOnNarrow ? "hidden" : "block",
      )}
    >
      <div
        aria-hidden={pull.offset === 0}
        className="overflow-hidden text-center text-xs text-ink-sub min-[960px]:hidden"
        style={{ height: pull.offset }}
      >
        <span className="inline-block pt-2">
          {pull.ready ? "離すと読み込み直します" : "引っぱって読み込み直す"}
        </span>
      </div>
      {reports.loading && items !== null && (
        <p
          role="status"
          className="m-0 py-2 text-center text-xs text-ink-sub min-[960px]:hidden"
        >
          読み込んでいます…
        </p>
      )}
      {body}
    </div>
  );
}

function ErrorNotice({ message }: { message: string }) {
  return (
    <Notice
      kind="error"
      title="通報を読み込めませんでした"
      className="m-4 min-[960px]:m-3"
    >
      {message}
    </Notice>
  );
}

function ErrorState({
  message,
  onReload,
}: {
  message: string;
  onReload: () => void;
}) {
  return (
    <div className="flex flex-col gap-3 p-4">
      <Notice kind="error" title="通報を読み込めませんでした">
        {message}
      </Notice>
      <Button variant="secondary" className="w-full" onClick={onReload}>
        もう一度読み込む
      </Button>
    </div>
  );
}
