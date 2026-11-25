"use client";

import { type FormEvent, useEffect, useId, useRef, useState } from "react";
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
import { fetchMe } from "@/lib/me/api";
import { NICKNAME_MAX_LENGTH, NICKNAME_MIN_LENGTH } from "@/lib/me/nickname";
import { placeBlock, placeBlockMessage } from "@/lib/post/block";
import { PLACE_MAX_ACCURACY_M } from "@/lib/post/config";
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

type PostSheetProps = {
  open: boolean;
  onClose: () => void;
  // 401 unauthorized が返ったら呼ぶ（A2 のログインへ戻す）。
  onLoginRequired: () => void;
};

// C1 投稿の作成：入力の段階（docs/pages/post.md、デザインキャンバス「C1 入力」）。
// 入力は下書き（lib/post/draft.ts）に持つので、閉じても残る。
// 置けない理由（位置・通信）は地図の上の帯に出すが、書くことは止めない（lib/post/block.ts）。
// 開いたら一度だけ、現在地をシートに隠れない部分の中央に移す。そのあとは自由に動かせる。
// プレビュー（P2）と送信は FE-11 の 2 つ目の PR で作る。
export function PostSheet({ open, onClose, onLoginRequired }: PostSheetProps) {
  const draft = usePostDraft();
  const geo = useGeolocation(true);
  const online = useOnline();
  const { map, campus } = useMapContext();
  const nickname = useNickname(open, onLoginRequired);
  const contentRef = useRef<HTMLDivElement>(null);
  const movedRef = useRef(false);
  const bodyId = useId();
  const handleId = useId();

  const position = displayedPosition(geo);
  const block = placeBlock({
    geo,
    campus,
    online,
    maxAccuracyM: PLACE_MAX_ACCURACY_M,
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

  const body = checkBody(draft.bodyText);
  const handle = checkHandleName(draft.handleName);
  const bodyErr = bodyError(body);
  const handleErr = handleNameError(handle);
  const readiness = previewReadiness(draft);
  const blockMessage = block ? placeBlockMessage(block) : null;

  function submit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    // プレビュー（P2）は FE-11 の 2 つ目の PR で開けるようにする。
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
      <Sheet open={open} onClose={onClose} title="Dropを置く">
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

            <Button
              type="submit"
              className="mt-2 w-full"
              disabled
              reason={
                readiness.ready ? "プレビューは準備中です" : readiness.reason
              }
            >
              プレビューを見る
            </Button>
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

// 開くたびに GET /v1/me でニックネームを読む（ハンドルネームの欄のプレースホルダーに使う）。
// 読めなければ null のまま（「ニックネーム」と出す）。401 のときはログインへ戻す。
function useNickname(
  open: boolean,
  onLoginRequired: () => void,
): string | null {
  const [nickname, setNickname] = useState<string | null>(null);

  useEffect(() => {
    if (!open) return;
    let active = true;
    void fetchMe().then((r) => {
      if (!active) return;
      if (r.ok) {
        setNickname(r.me.nickname);
        return;
      }
      if (r.code === "unauthorized") onLoginRequired();
    });
    return () => {
      active = false;
    };
  }, [open, onLoginRequired]);

  return nickname;
}
