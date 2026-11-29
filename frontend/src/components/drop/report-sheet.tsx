"use client";

import { type FormEvent, useEffect, useId, useRef, useState } from "react";
import { buttonClassName } from "@/components/ui/class-names";
import { ErrorIcon } from "@/components/ui/icons";
import { Notice } from "@/components/ui/notice";
import { Sheet } from "@/components/ui/sheet";
import {
  checkReportForm,
  detailError,
  REASON_REQUIRED_MESSAGE,
  REPORT_DETAIL_MAX_LENGTH,
  reportDropAt,
  type ReportResult,
  reportResult,
} from "@/lib/drop/report";
import { REPORT_REASONS, type ReportReasonCode } from "@/lib/guidelines";
import { countChars } from "@/lib/post/validate";

type Props = {
  // ?confirm=report を開いていて、通報できる Drop の中身を開いているか。
  open: boolean;
  dropId: string | null;
  // 閉じる・下へ払う・戻る。何も送らずに閉じる。
  onClose: () => void;
  // 送った結果（成功・409・404・401・403 guidelines_required）。シートの中に出す失敗は渡さない。
  onResult: (
    result: Exclude<ReportResult, { kind: "blocked" | "retry" }>,
  ) => void;
};

// 通報のシート（?confirm=report。デザインキャンバス「通報のシート」「通報の状態とエラー」）。B4 の上に重ねる。
// 入力はシートの中の部品が持つので、閉じると消える（開き直すと、まっさらから始める）。
export function ReportSheet({ open, dropId, onClose, onResult }: Props) {
  return (
    <Sheet open={open} onClose={onClose} title="このDropを通報する" tall>
      {dropId && (
        <ReportForm key={dropId} dropId={dropId} onResult={onResult} />
      )}
    </Sheet>
  );
}

type SendStatus =
  | { kind: "idle" }
  | { kind: "sending" }
  // blocked なら、もう押せない（投稿停止中など）。
  | { kind: "failed"; message: string; blocked: boolean };

function ReportForm({
  dropId,
  onResult,
}: {
  dropId: string;
  onResult: Props["onResult"];
}) {
  const [reason, setReason] = useState<ReportReasonCode | null>(null);
  const [detail, setDetail] = useState("");
  const [status, setStatus] = useState<SendStatus>({ kind: "idle" });
  const controllerRef = useRef<AbortController | null>(null);
  const detailId = useId();
  const hintId = useId();

  // 閉じたら（外れたら）、通信を中断して結果を捨てる。
  useEffect(() => () => controllerRef.current?.abort(), []);

  const check = checkReportForm({ reason, detail });
  const detailErr = detailError(check);
  const sending = status.kind === "sending";
  const blocked = status.kind === "failed" && status.blocked;
  const disabled = sending || blocked || check.kind !== "ready";
  const hint = check.kind === "no_reason" ? REASON_REQUIRED_MESSAGE : null;

  async function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (disabled || reason === null) return;
    const controller = new AbortController();
    controllerRef.current = controller;
    setStatus({ kind: "sending" });
    const outcome = await reportDropAt(
      dropId,
      reason,
      detail,
      controller.signal,
    );
    if (controller.signal.aborted) return;
    controllerRef.current = null;
    const result = reportResult(outcome);
    switch (result.kind) {
      case "blocked":
      case "retry":
        // 選んだ理由と補足は残す。
        setStatus({
          kind: "failed",
          message: result.message,
          blocked: result.kind === "blocked",
        });
        return;
      default:
        setStatus({ kind: "idle" });
        onResult(result);
    }
  }

  return (
    <form
      onSubmit={(e) => void submit(e)}
      noValidate
      aria-busy={sending || undefined}
      className="flex flex-1 flex-col gap-3.5"
    >
      <p className="-mt-2 m-0 text-[13px] leading-[1.7] text-ink-sub">
        運営が中身を確かめます。だれが通報したかは、投稿者には伝わりません。
        {/* 同じタブで移る。<Link> は history.state を作り直すので使わない（use-overlay.ts）。 */}
        <a href="/guidelines" className="font-bold text-primary">
          ガイドライン
        </a>
      </p>

      <fieldset disabled={sending} className="m-0 flex flex-col border-0 p-0">
        <legend className="p-0 pb-1.5 text-[13px] font-bold">
          理由（1つ選ぶ）
        </legend>
        {REPORT_REASONS.map((r, i) => {
          const checked = reason === r.code;
          return (
            <label
              key={r.code}
              className={[
                "-mx-4 flex min-h-[46px] cursor-pointer items-center gap-3 border-t border-divider px-4 text-sm",
                i === REPORT_REASONS.length - 1 && "border-b",
                checked && "bg-card font-bold text-primary",
              ]
                .filter(Boolean)
                .join(" ")}
            >
              <input
                type="radio"
                name="reason"
                value={r.code}
                checked={checked}
                onChange={() => setReason(r.code)}
                className="m-0 size-5 shrink-0 accent-primary"
              />
              {r.label}
            </label>
          );
        })}
      </fieldset>

      <div className="flex flex-col gap-1.5">
        <label htmlFor={detailId} className="text-[13px] font-bold">
          補足 <span className="font-normal text-ink-sub">任意</span>
        </label>
        <div
          className={
            detailErr
              ? "relative rounded-xl border-2 border-error px-[13px] pt-[9px] pb-[27px]"
              : "relative rounded-xl border border-line px-3.5 pt-2.5 pb-7 focus-within:outline-2 focus-within:outline-primary"
          }
        >
          <textarea
            id={detailId}
            name="detail"
            rows={2}
            value={detail}
            disabled={sending}
            onChange={(e) => setDetail(e.target.value)}
            placeholder="どこが問題か"
            aria-invalid={detailErr ? true : undefined}
            aria-describedby={
              detailErr
                ? `${detailId}-count ${detailId}-error`
                : `${detailId}-count`
            }
            className="block max-h-48 w-full resize-none border-0 bg-transparent p-0 text-[16px] leading-[1.7] text-ink outline-none [field-sizing:content]"
          />
          <span
            id={`${detailId}-count`}
            className={
              detailErr
                ? "absolute right-3 bottom-1.5 text-xs font-bold text-error tabular-nums"
                : "absolute right-3 bottom-1.5 text-xs text-ink-sub tabular-nums"
            }
          >
            <span className="sr-only">文字数</span>
            {countChars(detail)} / {REPORT_DETAIL_MAX_LENGTH}
          </span>
        </div>
        {detailErr && (
          <p
            id={`${detailId}-error`}
            className="m-0 flex items-center gap-1.5 text-xs text-error"
          >
            <ErrorIcon size={14} className="shrink-0" />
            {detailErr}
          </p>
        )}
      </div>

      <div className="mt-auto flex flex-col gap-2.5">
        {status.kind === "failed" && (
          <Notice kind="error" title={status.message} />
        )}
        <div className="flex flex-col gap-1.5">
          <button
            type="submit"
            disabled={disabled}
            aria-describedby={hint ? hintId : undefined}
            className={buttonClassName("primary", "w-full")}
          >
            {sending ? "送っています…" : "通報する"}
          </button>
          {hint && (
            <p id={hintId} className="m-0 text-center text-xs text-ink-sub">
              {hint}
            </p>
          )}
        </div>
      </div>
    </form>
  );
}
