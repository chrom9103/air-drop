"use client";

import { type FormEvent, useId, useRef, useState } from "react";
import { Button } from "@/components/ui/button";
import { Modal } from "@/components/ui/modal";
import { Notice } from "@/components/ui/notice";
import { AlertIcon } from "@/components/ui/icons";
import { joinClassNames } from "@/components/ui/class-names";
import { updateNickname } from "@/lib/me/api";
import { NICKNAME_MAX_LENGTH } from "@/lib/me/nickname";
import {
  checkNicknameField,
  nicknameLength,
  nicknameSaveFailure,
} from "@/lib/settings/nickname-form";

type Props = {
  open: boolean;
  // いまのニックネーム。開くたびに欄に入れる。
  nickname: string | null;
  onCancel: () => void;
  // 保存できた。保存したニックネーム（サーバーが前後の空白を除いたもの）を渡す。
  onSaved: (nickname: string | null) => void;
  onLoginRequired: () => void;
  onOnboardingRequired: () => void;
};

// ニックネームを変える（?confirm=nickname。デザインキャンバス「D3 の状態とエラー」）。
// 字数は欄の右に「n/16」で出し、範囲外なら欄を赤くして、欄の下に理由を出す（送る前に止める）。
// 送っている間は保存ボタンを「保存しています…」にして押せなくする。
// 失敗（通信・429・500）は欄の下に出し、入力は残す。戻るボタンで閉じても、通信は最後まで待ち、通れば名前を新しくする。
export function NicknameDialog({
  open,
  nickname,
  onCancel,
  onSaved,
  onLoginRequired,
  onOnboardingRequired,
}: Props) {
  const inputId = useId();
  const messageId = useId();
  const [value, setValue] = useState(nickname ?? "");
  const [saving, setSaving] = useState(false);
  // サーバーに断られた・送れなかったときの文言。入力を変えたら消す。
  const [serverError, setServerError] = useState<{
    kind: "field" | "retry";
    message: string;
  } | null>(null);
  const savingRef = useRef(false);

  // 開くたびに、いまのニックネームから始める（前に開いたときの入力や失敗は残さない）。
  const [wasOpen, setWasOpen] = useState(open);
  if (open !== wasOpen) {
    setWasOpen(open);
    if (open) {
      setValue(nickname ?? "");
      setServerError(null);
    }
  }

  const field = checkNicknameField(value);
  const length = nicknameLength(value);
  const fieldMessage = !field.ok
    ? field.message
    : serverError?.kind === "field"
      ? serverError.message
      : null;
  const invalid = fieldMessage !== null;

  async function save(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (!field.ok || savingRef.current) return;
    savingRef.current = true;
    setSaving(true);
    setServerError(null);
    const r = await updateNickname(field.value);
    savingRef.current = false;
    setSaving(false);
    if (r.ok) {
      onSaved(r.me.nickname);
      return;
    }
    const f = nicknameSaveFailure(r.code);
    switch (f.kind) {
      case "login":
        onLoginRequired();
        return;
      case "onboarding":
        onOnboardingRequired();
        return;
      default:
        setServerError(f);
    }
  }

  return (
    <Modal open={open} onClose={onCancel} title="ニックネームを変える">
      <form onSubmit={save} noValidate className="flex flex-col gap-5">
        <div className="flex flex-col gap-1.5">
          <label htmlFor={inputId} className="text-[13px] font-bold">
            ニックネーム
          </label>
          <div className="relative">
            <input
              id={inputId}
              value={value}
              onChange={(e) => {
                setValue(e.target.value);
                setServerError(null);
              }}
              maxLength={NICKNAME_MAX_LENGTH * 2}
              autoComplete="nickname"
              aria-invalid={invalid}
              aria-describedby={messageId}
              className={joinClassNames(
                "h-12 w-full rounded-xl bg-white pr-14 text-[16px] text-ink outline-none focus-visible:outline-2 focus-visible:outline-primary",
                invalid
                  ? "border-2 border-error pl-[13px]"
                  : "border border-line pl-3.5",
              )}
            />
            <span
              aria-hidden="true"
              className={joinClassNames(
                "absolute top-1/2 right-3 -translate-y-1/2 text-xs tabular-nums",
                length > NICKNAME_MAX_LENGTH
                  ? "font-bold text-error"
                  : "text-ink-sub",
              )}
            >
              {length}/{NICKNAME_MAX_LENGTH}
            </span>
          </div>
          <div id={messageId}>
            {fieldMessage ? (
              <p className="m-0 flex items-center gap-1.5 text-xs text-error">
                <AlertIcon size={14} className="flex-none" />
                {fieldMessage}
              </p>
            ) : (
              <p className="m-0 text-xs leading-[1.6] text-ink-sub">
                変えても、置いたDropの表示名は変わりません
              </p>
            )}
          </div>
        </div>
        {serverError?.kind === "retry" && (
          <Notice kind="error" title={serverError.message} />
        )}
        <div className="flex flex-col gap-2.5">
          <Button
            type="submit"
            className="w-full"
            disabled={!field.ok || saving}
          >
            {saving ? "保存しています…" : "保存する"}
          </Button>
          <Button variant="secondary" className="w-full" onClick={onCancel}>
            やめる
          </Button>
        </div>
      </form>
    </Modal>
  );
}
