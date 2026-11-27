"use client";

import { type FormEvent, useId, useRef, useState } from "react";
import { Button } from "@/components/ui/button";
import { Modal } from "@/components/ui/modal";
import { Notice } from "@/components/ui/notice";
import { deleteAccount } from "@/lib/me/api";
import {
  deleteConfirmed,
  deleteConfirmWord,
  deleteOutcome,
} from "@/lib/settings/account";

type Props = {
  open: boolean;
  // いまのニックネーム。確かめのために入力してもらう（なければ「削除」）。
  nickname: string | null;
  onCancel: () => void;
  // 消えた（204・404）。ログアウトして A1 へ戻す。
  onDeleted: () => void;
  onLoginRequired: () => void;
};

// アカウント削除の確かめ（?confirm=delete-account。デザインキャンバス「アカウント削除の確かめ」）。
// 消えるものを並べ、いまのニックネームを入力すると「アカウントを削除する」を押せる（押せない理由は欄の下の文が兼ねる）。
// 「拾った人の一覧からも消えます」は、D1 の削除の確かめと同じく、lists.md の未決事項が決まるまで書かない。
// 削除している途中は、Esc と「やめる」で閉じられなくする。Android の戻るボタンは止められないので、
// 閉じられても通信は最後まで待ち、結果に合わせて画面を移す（呼び出し側の onDeleted が、閉じた後でも動く）。
export function DeleteAccountDialog({
  open,
  nickname,
  onCancel,
  onDeleted,
  onLoginRequired,
}: Props) {
  const inputId = useId();
  const hintId = useId();
  const [value, setValue] = useState("");
  const [deleting, setDeleting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const deletingRef = useRef(false);

  // 開くたびに、空の欄から始める。
  const [wasOpen, setWasOpen] = useState(open);
  if (open !== wasOpen) {
    setWasOpen(open);
    if (open) {
      setValue("");
      setError(null);
    }
  }

  const word = deleteConfirmWord(nickname);
  const confirmed = deleteConfirmed(value, nickname);

  async function remove(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (!confirmed || deletingRef.current) return;
    deletingRef.current = true;
    setDeleting(true);
    setError(null);
    const outcome = deleteOutcome(await deleteAccount());
    switch (outcome.kind) {
      case "deleted":
        // 画面を移すまで押せないままにする。
        onDeleted();
        return;
      case "login":
        onLoginRequired();
        return;
      case "retry":
        deletingRef.current = false;
        setDeleting(false);
        setError(outcome.message);
    }
  }

  function cancel() {
    if (deletingRef.current) return;
    onCancel();
  }

  return (
    <Modal
      open={open}
      onClose={cancel}
      title="アカウントを削除しますか？"
      description="次のものがすべて消え、元に戻せません。"
    >
      <form onSubmit={remove} noValidate className="flex flex-col gap-4">
        <div className="flex flex-col gap-2 text-sm leading-[1.7]">
          <ul className="m-0 rounded-[10px] bg-placeholder py-2.5 pr-3 pl-7 text-ink">
            <li>置いたDrop</li>
            <li>拾ったDropの記録</li>
            <li>写真と音声のファイル</li>
            <li>ニックネームと O2 タンク</li>
          </ul>
          <p className="m-0 text-ink-sub">
            同じDiscordアカウントでログインし直すと、はじめから使えます
          </p>
        </div>
        <div className="flex flex-col gap-1.5">
          <label htmlFor={inputId} className="text-[13px] font-bold">
            確かめのため、
            {nickname === null ? "「削除」" : `ニックネーム「${word}」`}
            を入力してください
          </label>
          <input
            id={inputId}
            value={value}
            onChange={(e) => setValue(e.target.value)}
            disabled={deleting}
            autoComplete="off"
            autoCapitalize="off"
            spellCheck={false}
            aria-describedby={hintId}
            className="h-12 rounded-xl border border-line bg-white px-3.5 text-[16px] text-ink outline-none focus-visible:outline-2 focus-visible:outline-primary"
          />
          <span id={hintId} className="text-xs text-ink-sub">
            {nickname === null
              ? "「削除」と入力すると、下のボタンを押せます"
              : "いまのニックネームと同じになると、下のボタンを押せます"}
          </span>
        </div>
        {error && <Notice kind="error" title={error} />}
        <div className="flex flex-col gap-2.5">
          <Button
            type="submit"
            variant="danger"
            className="w-full"
            disabled={!confirmed || deleting}
          >
            {deleting ? "削除しています…" : "アカウントを削除する"}
          </Button>
          <Button
            variant="secondary"
            className="w-full"
            disabled={deleting}
            onClick={cancel}
          >
            やめる
          </Button>
        </div>
      </form>
    </Modal>
  );
}
