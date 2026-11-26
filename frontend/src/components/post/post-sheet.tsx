"use client";

import { type FormEvent, useEffect, useId, useRef } from "react";
import { useMapContext } from "@/components/map/map-context";
import { Button } from "@/components/ui/button";
import { ErrorIcon } from "@/components/ui/icons";
import { Notice } from "@/components/ui/notice";
import { Sheet } from "@/components/ui/sheet";
import { useGeolocation } from "@/hooks/use-geolocation";
import { useOnline } from "@/hooks/use-online";
import { usePostDraft } from "@/hooks/use-post-draft";
import { LOCATE_ZOOM } from "@/lib/map/config";
import { displayedPosition } from "@/lib/map/location";
import { NICKNAME_MAX_LENGTH, NICKNAME_MIN_LENGTH } from "@/lib/me/nickname";
import { actionBlock, placeInputMessage } from "@/lib/location/action-block";
import { MAX_ACCURACY_M } from "@/lib/location/config";
import { postDraft } from "@/lib/post/draft";
import {
  BODY_MAX_LENGTH,
  bodyError,
  checkBody,
  checkHandleName,
  countChars,
  handleNameError,
  previewReadiness,
} from "@/lib/post/validate";
import { resetPageZoom } from "@/lib/viewport/reset-zoom";
import { PhotoField, usePhotoPicker } from "./photo-field";

type PostSheetProps = {
  open: boolean;
  onClose: () => void;
  // 「プレビューを見る」。入力が正しいときだけ呼ぶ。
  onPreview: () => void;
  // 投稿時点のニックネーム（GET /v1/me）。読めていなければ null。
  nickname: string | null;
  // 送信が 400 invalid_request で断られたときの文言。入力を変えたら呼び出し側で消す。
  submitError: string | null;
};

// C1 投稿の作成：入力の段階（docs/pages/post.md、デザインキャンバス「C1 入力」）。本文・写真・ハンドルネーム。
// 入力は下書き（lib/post/draft.ts）に持つので、閉じても残る。
// 置けない理由（位置・通信）は地図の上の帯に出すが、書くことは止めない（lib/location/action-block.ts）。
// 開いたら一度だけ、現在地をシートに隠れない部分の中央に移す。そのあとは自由に動かせる。
// 「プレビューを見る」でプレビュー（P2。post-preview.tsx）へ進む。
// 入力欄で Safari に拡大されたままにならないよう、閉じたら倍率を戻す（lib/viewport/reset-zoom.ts）。
// 戻るのスワイプなど、submit・close を通らない閉じ方もあるので、open が false になったときにも戻す。
export function PostSheet({
  open,
  onClose,
  onPreview,
  nickname,
  submitError,
}: PostSheetProps) {
  const draft = usePostDraft();
  const photo = usePhotoPicker();
  const geo = useGeolocation(true);
  const online = useOnline();
  const { map, campus } = useMapContext();
  const contentRef = useRef<HTMLDivElement>(null);
  const movedRef = useRef(false);
  const wasOpenRef = useRef(open);
  const bodyId = useId();
  const handleId = useId();

  const position = displayedPosition(geo);
  const block = actionBlock({
    geo,
    campus,
    online,
    maxAccuracyM: MAX_ACCURACY_M,
  });

  // 開いたら一度だけ、現在地へ移る。位置がまだなければ、分かったときに移る。
  // padding を渡すと地図に残り、ほかの移動までずれるので、offset でシートの高さの半分だけ上にずらす。
  useEffect(() => {
    if (!open) {
      movedRef.current = false;
      return;
    }
    if (movedRef.current || !map || !position) return;
    movedRef.current = true;
    // offsetHeight は transform（出入りのスライド）の影響を受けないので、開き終わる前でも高さが分かる。
    const sheetHeight =
      contentRef.current?.closest("section")?.offsetHeight ?? 0;
    map.easeTo({
      center: [position.lng, position.lat],
      zoom: LOCATE_ZOOM,
      offset: [0, -sheetHeight / 2],
    });
  }, [open, map, position]);

  // どの経路で閉じても倍率を戻す。submit・close では、閉じるアニメーションの間に入力欄へ
  // フォーカスが残らないよう先に呼んでいる。重ねて呼んでも元の viewport に戻る。
  useEffect(() => {
    if (wasOpenRef.current && !open) resetPageZoom();
    wasOpenRef.current = open;
  }, [open]);

  const body = checkBody(draft.bodyText);
  const handle = checkHandleName(draft.handleName);
  const bodyErr = bodyError(body);
  const handleErr = handleNameError(handle);
  // 写真を縮めている間は、写真のないプレビューにならないよう進めない。
  const readiness =
    photo.status === "compressing"
      ? { ready: false as const, reason: "写真を準備しています" }
      : previewReadiness(draft);
  const blockMessage = block ? placeInputMessage(block) : null;

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (!readiness.ready) return;
    resetPageZoom();
    onPreview();
  }

  function close() {
    resetPageZoom();
    onClose();
  }

  return (
    <>
      {open && blockMessage && (
        <Notice
          kind="warning"
          title={blockMessage.title}
          className="fixed inset-x-4 top-4 z-10 mx-auto max-w-lg shadow-float"
        >
          {blockMessage.body}
        </Notice>
      )}
      <Sheet open={open} onClose={close} title="Dropを置く">
        <div ref={contentRef}>
          <form onSubmit={submit} noValidate className="flex flex-col gap-3.5">
            <div className="flex flex-col gap-1.5">
              <div
                className={
                  bodyErr
                    ? "relative rounded-xl border-2 border-error px-[13px] pt-[9px] pb-[27px]"
                    : "relative rounded-xl border border-line px-3.5 pt-2.5 pb-7 focus-within:outline-2 focus-within:outline-primary"
                }
              >
                <label htmlFor={bodyId} className="sr-only">
                  テキスト
                </label>
                <textarea
                  id={bodyId}
                  name="body_text"
                  rows={3}
                  value={draft.bodyText}
                  onChange={(e) =>
                    postDraft.update({ bodyText: e.target.value })
                  }
                  placeholder="いま、ここで見たこと"
                  aria-invalid={bodyErr ? true : undefined}
                  aria-describedby={
                    bodyErr
                      ? `${bodyId}-count ${bodyId}-error`
                      : `${bodyId}-count`
                  }
                  className="block max-h-48 w-full resize-none border-0 bg-transparent p-0 text-[16px] leading-[1.7] text-ink outline-none [field-sizing:content]"
                />
                <span
                  id={`${bodyId}-count`}
                  className={
                    bodyErr
                      ? "absolute right-3 bottom-1.5 text-xs font-bold text-error tabular-nums"
                      : "absolute right-3 bottom-1.5 text-xs text-ink-sub tabular-nums"
                  }
                >
                  <span className="sr-only">文字数</span>
                  {countChars(draft.bodyText)} / {BODY_MAX_LENGTH}
                </span>
              </div>
              {bodyErr && (
                <FieldError id={`${bodyId}-error`}>{bodyErr}</FieldError>
              )}
            </div>

            <PhotoField image={draft.image} picker={photo} />

            <div className="flex flex-col gap-1">
              <label htmlFor={handleId} className="text-xs text-ink-sub">
                ハンドルネーム（任意・{NICKNAME_MIN_LENGTH}〜
                {NICKNAME_MAX_LENGTH}
                字）
              </label>
              <input
                id={handleId}
                name="handle_name"
                type="text"
                value={draft.handleName}
                onChange={(e) =>
                  postDraft.update({ handleName: e.target.value })
                }
                // 貼り付けなどで極端に長くならないよう、上限の 2 倍で止める（A4 のニックネームと同じ）。
                maxLength={NICKNAME_MAX_LENGTH * 2}
                autoComplete="off"
                // 空欄ならニックネームで投稿されることを、欄の中に示す（post.md）。
                placeholder={nickname ?? "ニックネーム"}
                aria-invalid={handleErr ? true : undefined}
                aria-describedby={
                  handleErr
                    ? `${handleId}-hint ${handleId}-error`
                    : `${handleId}-hint`
                }
                className={
                  handleErr
                    ? "h-11 rounded-xl border-2 border-error bg-white px-[13px] text-[16px] text-ink outline-none"
                    : "h-11 rounded-xl border border-line bg-white px-3.5 text-[16px] text-ink outline-none focus-visible:outline-2 focus-visible:outline-primary"
                }
              />
              <span id={`${handleId}-hint`} className="sr-only">
                {nickname
                  ? `空欄なら「${nickname}」で投稿されます`
                  : "空欄ならニックネームで投稿されます"}
              </span>
              {handleErr && (
                <FieldError id={`${handleId}-error`}>{handleErr}</FieldError>
              )}
            </div>

            <div className="mt-2 flex flex-col gap-2">
              {submitError && (
                <Notice kind="error" title="Dropを置けませんでした">
                  {submitError}
                </Notice>
              )}
              <Button
                type="submit"
                className="w-full"
                disabled={!readiness.ready}
                reason={readiness.ready ? undefined : readiness.reason}
              >
                プレビューを見る
              </Button>
            </div>
          </form>
        </div>
      </Sheet>
    </>
  );
}

function FieldError({ id, children }: { id: string; children: string }) {
  return (
    <p id={id} className="m-0 flex items-center gap-1.5 text-xs text-error">
      <ErrorIcon size={14} className="shrink-0" />
      {children}
    </p>
  );
}
