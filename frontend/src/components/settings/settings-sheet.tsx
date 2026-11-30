"use client";

import { Button } from "@/components/ui/button";
import {
  ChevronRightIcon,
  DiscordIcon,
  DocumentIcon,
  LogoutIcon,
  PencilIcon,
  ShieldIcon,
} from "@/components/ui/icons";
import { Notice } from "@/components/ui/notice";
import { Sheet } from "@/components/ui/sheet";
import { Toast } from "@/components/ui/toast";
import { type SettingsState, useSettings } from "@/hooks/use-settings";
import { useTimedMessage } from "@/hooks/use-timed-message";
import { type ConfirmName, parseOverlay } from "@/lib/overlay/query";
import { SETTINGS_NOTICE_MS } from "@/lib/settings/config";
import { DeleteAccountDialog } from "./delete-account-dialog";
import { NicknameDialog } from "./nickname-dialog";

// 設定のカードは地図に 1 つだけなので、固定の ID にする。
const LOGO_GRADIENT_ID = "settings-logo";

const ROW_CLASS =
  "grid min-h-14 items-center gap-3 border-b border-divider text-[15px] text-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary";

type Props = {
  // 設定（?sheet=settings）を開いているか。
  open: boolean;
  // いちばん上のモーダル（?confirm=...）。
  confirm: ConfirmName | null;
  onClose: () => void;
  onOpenConfirm: (name: ConfirmName) => void;
  onCloseConfirm: () => void;
  onLoginRequired: () => void;
  onOnboardingRequired: () => void;
  // ログアウトを押した。確かめは出さない（すぐにログインし直せて、データは消えないため）。
  onSignOut: () => void;
  // アカウントを削除できた。
  onAccountDeleted: () => void;
};

// 設定（D3。デザインキャンバス「D3 設定（案B 名前のカード）」）。docs/pages/lists.md。
// 上に名前のカード（ニックネーム・Discord でログインしていること・「ニックネームを変える」）、
// その下にガイドライン・（運営なら）管理画面・ログアウトの行、アカウント削除は下に離して置く。
// 一覧（D1・D2）と同じく、地図の上 56px だけを残して高さを固定する。
// 「ニックネームを変えました」の知らせはシートの外に出す（閉じても残し、シートより前に重ねる）。
export function SettingsSheet({
  open,
  confirm,
  onClose,
  onOpenConfirm,
  onCloseConfirm,
  onLoginRequired,
  onOnboardingRequired,
  onSignOut,
  onAccountDeleted,
}: Props) {
  const settings = useSettings(open, onLoginRequired);
  const [notice, showNotice] = useTimedMessage(SETTINGS_NOTICE_MS);
  const ready = settings.state.phase === "ready" ? settings.state : null;

  return (
    <>
      <Sheet open={open} onClose={onClose} title="設定" tall>
        <NameCard
          state={settings.state}
          onReload={settings.reload}
          onEdit={() => onOpenConfirm("nickname")}
        />
        <nav
          aria-label="その他"
          className="flex flex-col border-t border-divider"
        >
          {/* 同じタブで移る。<Link> は history.state を作り直すので使わない（use-overlay.ts）。 */}
          <a
            href="/guidelines"
            className={`${ROW_CLASS} grid-cols-[24px_minmax(0,1fr)_16px] no-underline`}
          >
            <DocumentIcon className="text-ink-sub" />
            <span>ガイドライン</span>
            <ChevronRightIcon className="text-ink-sub" />
          </a>
          {/* 運営にだけ出す（デザインキャンバス「D3 設定（運営のとき）」）。運営でなければ /admin は proxy が止める。 */}
          {ready?.isAdmin && (
            <a
              href="/admin"
              className={`${ROW_CLASS} grid-cols-[24px_minmax(0,1fr)_auto_16px] no-underline`}
            >
              <ShieldIcon className="text-ink-sub" />
              <span>管理画面</span>
              <span className="rounded-[10px] bg-placeholder px-2 py-0.5 text-xs font-bold text-ink-sub">
                運営向け
              </span>
              <ChevronRightIcon className="text-ink-sub" />
            </a>
          )}
          <button
            type="button"
            onClick={onSignOut}
            className={`${ROW_CLASS} cursor-pointer grid-cols-[24px_minmax(0,1fr)] bg-transparent p-0 text-left`}
          >
            <LogoutIcon className="text-ink-sub" />
            ログアウト
          </button>
        </nav>
        {/* 読み込むまでは、確かめに使うニックネームが分からないので押せない。 */}
        <button
          type="button"
          disabled={ready === null}
          onClick={() => onOpenConfirm("delete-account")}
          className="mt-auto h-11 cursor-pointer self-center bg-transparent px-4 text-sm font-bold text-error focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary disabled:cursor-default disabled:opacity-40"
        >
          アカウントを削除
        </button>
      </Sheet>
      <NicknameDialog
        open={open && confirm === "nickname" && ready !== null}
        nickname={ready?.nickname ?? null}
        onCancel={onCloseConfirm}
        onSaved={(nickname) => {
          settings.setNickname(nickname);
          // 保存している間に戻るボタンで閉じていたら、閉じ直さない（下のシートまで閉じないように）。
          if (parseOverlay(window.location.search).confirm === "nickname") {
            onCloseConfirm();
          }
          showNotice("ニックネームを変えました");
        }}
        onLoginRequired={onLoginRequired}
        onOnboardingRequired={onOnboardingRequired}
      />
      <DeleteAccountDialog
        open={open && confirm === "delete-account" && ready !== null}
        nickname={ready?.nickname ?? null}
        onCancel={onCloseConfirm}
        onDeleted={onAccountDeleted}
        onLoginRequired={onLoginRequired}
      />
      <Toast message={notice} />
    </>
  );
}

type NameCardProps = {
  state: SettingsState;
  onReload: () => void;
  onEdit: () => void;
};

// 名前のカード。読み込み中は同じ高さの面を出し、読み込めなければ「もう一度試す」を出す。
function NameCard({ state, onReload, onEdit }: NameCardProps) {
  if (state.phase === "loading") {
    return (
      <div className="h-[152px] rounded-2xl bg-placeholder">
        <span className="sr-only">読み込んでいます</span>
      </div>
    );
  }

  if (state.phase === "error") {
    return (
      <div className="flex flex-col gap-3">
        <Notice kind="error" title="ニックネームを読み込めませんでした">
          {state.message}
        </Notice>
        <Button variant="secondary" className="w-full" onClick={onReload}>
          もう一度試す
        </Button>
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-2.5">
      <div className="grid grid-cols-[56px_minmax(0,1fr)] items-center gap-3.5 rounded-2xl border border-card-line bg-card p-4">
        <div
          aria-hidden="true"
          className="flex size-14 items-center justify-center rounded-full border border-line bg-white"
        >
          <svg width="26" height="30" viewBox="0 0 120 120">
            <defs>
              <linearGradient
                id={LOGO_GRADIENT_ID}
                x1="0.2"
                y1="0"
                x2="0.8"
                y2="1"
              >
                <stop offset="0" stopColor="var(--color-drop)" />
                <stop offset="1" stopColor="var(--color-accent)" />
              </linearGradient>
            </defs>
            <path
              d="M60 10 C60 10 30 46 30 68 A30 30 0 0 0 90 68 C90 46 60 10 60 10 Z"
              fill="none"
              stroke={`url(#${LOGO_GRADIENT_ID})`}
              strokeWidth="10"
              strokeLinejoin="round"
            />
          </svg>
        </div>
        <div className="flex min-w-0 flex-col gap-0.5">
          <span className="text-xs text-ink-sub">ニックネーム</span>
          <strong className="truncate text-xl leading-[1.4]">
            {state.nickname ?? "未設定"}
          </strong>
          <span className="flex min-w-0 items-center gap-1.5 text-xs text-ink-sub">
            <DiscordIcon size={14} className="flex-none text-discord" />
            {state.discordName === null ? (
              <span>Discordでログイン中</span>
            ) : (
              <span className="truncate">
                <span className="sr-only">Discordでログイン中：</span>
                {state.discordName}
              </span>
            )}
          </span>
        </div>
        <button
          type="button"
          onClick={onEdit}
          className="col-span-full flex h-11 cursor-pointer items-center justify-center gap-1.5 rounded-full border border-line bg-white text-sm font-bold text-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
        >
          <PencilIcon />
          ニックネームを変える
        </button>
      </div>
      <p className="m-0 text-xs leading-[1.6] text-ink-sub">
        変えても、置いたDropの表示名は変わりません
      </p>
    </div>
  );
}
