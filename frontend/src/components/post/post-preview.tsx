"use client";

import { AnimatePresence, MotionConfig, motion } from "motion/react";
import { type KeyboardEvent, useEffect, useId, useRef } from "react";
import { DropCard } from "@/components/drop/drop-card";
import { useMapContext } from "@/components/map/map-context";
import { Notice } from "@/components/ui/notice";
import { useGeolocation } from "@/hooks/use-geolocation";
import { useOnline } from "@/hooks/use-online";
import type { GeoPosition } from "@/lib/geolocation/state";
import { LOCATE_ZOOM } from "@/lib/map/config";
import { displayedPosition } from "@/lib/map/location";
import { actionBlock, actionBlockMessage } from "@/lib/location/action-block";
import { MAX_ACCURACY_M } from "@/lib/location/config";
import { LONG_PRESS_MS, PREVIEW_ANCHOR_Y } from "@/lib/post/config";
import type { Draft } from "@/lib/post/draft";
import { checkBody, checkHandleName } from "@/lib/post/validate";
import { LongPressButton } from "./long-press-button";

export type PlaceStatus =
  | { kind: "idle" }
  | { kind: "sending" }
  // 失敗した。P2 のまま帯を出し、もう一度長押しで送れるようにする。
  | { kind: "failed"; message: string };

type PostPreviewProps = {
  open: boolean;
  draft: Draft;
  // 投稿時点のニックネーム（GET /v1/me）。読めていなければ null。
  nickname: string | null;
  status: PlaceStatus;
  // 「直す」・戻るボタン・Esc。入力の段階に戻る。
  onBack: () => void;
  // 長押しが満ちた、または確かめのモーダルで「置く」を押した。position はその瞬間の位置。
  onPlace: (position: GeoPosition) => void;
  // 長押しの代わりの道（確かめのモーダル）を開く。
  onConfirm: () => void;
};

// C1 のプレビュー（P2。デザインキャンバス「C1 プレビュー：長押しで落とす」）。
// 入力のシートとは別の全画面で、地図の上にカードを浮かせ、長押しで落とす。
// 落ちる場所（現在地）は画面の決まった位置（PREVIEW_ANCHOR_Y）に合わせて追いかけ、地図は動かせなくする。
// 置けない理由（位置・通信）があるときは、帯で理由を出して長押しを押せなくする（lib/location/action-block.ts）。
export function PostPreview(props: PostPreviewProps) {
  return (
    <MotionConfig reducedMotion="user">
      <AnimatePresence>
        {props.open && <PreviewPanel key="preview" {...props} />}
      </AnimatePresence>
    </MotionConfig>
  );
}

function PreviewPanel({
  draft,
  nickname,
  status,
  onBack,
  onPlace,
  onConfirm,
}: Omit<PostPreviewProps, "open">) {
  const geo = useGeolocation(true);
  const online = useOnline();
  const { map, campus, setControlsHidden } = useMapContext();
  const ref = useRef<HTMLElement>(null);
  const titleId = useId();
  const noticeId = useId();
  const zoomedRef = useRef(false);

  const position = displayedPosition(geo);
  const block = actionBlock({
    geo,
    campus,
    online,
    maxAccuracyM: MAX_ACCURACY_M,
  });
  const sending = status.kind === "sending";

  // 開いたら、キーボードや読み上げの位置をこの画面へ移す。
  useEffect(() => {
    ref.current?.focus();
  }, []);

  // 開いている間は、地図の上のボタン（「現在地へ」）を隠す。
  useEffect(() => {
    setControlsHidden(true);
    return () => setControlsHidden(false);
  }, [setControlsHidden]);

  // 現在地を、画面の決まった位置に合わせて追いかける。拡大率は最初の 1 回だけ合わせる。
  // padding を渡すと地図に残るので、offset で中央からずらす。
  useEffect(() => {
    if (!map || !position) return;
    const height = map.getContainer().clientHeight;
    map.easeTo({
      center: [position.lng, position.lat],
      offset: [0, (PREVIEW_ANCHOR_Y - 0.5) * height],
      ...(zoomedRef.current ? {} : { zoom: LOCATE_ZOOM }),
    });
    zoomedRef.current = true;
  }, [map, position]);

  const body = checkBody(draft.bodyText);
  const handle = checkHandleName(draft.handleName);
  const displayName =
    handle.kind === "ok" ? handle.value : (nickname ?? "ニックネーム");

  function place() {
    if (!position || block || sending) return;
    onPlace(position);
  }

  function handleKeyDown(e: KeyboardEvent<HTMLElement>) {
    if (e.key === "Escape" && !sending) {
      e.stopPropagation();
      onBack();
    }
  }

  const blockMessage = block ? actionBlockMessage(block, "place") : null;

  return (
    <motion.section
      ref={ref}
      role="dialog"
      aria-modal="false"
      aria-labelledby={titleId}
      tabIndex={-1}
      onKeyDown={handleKeyDown}
      initial={{ opacity: 0 }}
      animate={{ opacity: 1 }}
      exit={{ opacity: 0 }}
      transition={{ duration: 0.2 }}
      // 地図の上を覆い、ドラッグや拡大縮小を地図に届けない（落ちる場所をカードの真下からずらさないため）。
      className="fixed inset-0 z-10 touch-none outline-none"
    >
      <h2 id={titleId} className="sr-only">
        プレビュー。拾った人にはこう見えます
      </h2>

      {!sending && (
        <button
          type="button"
          onClick={onBack}
          className="absolute top-4 left-4 inline-flex h-11 cursor-pointer items-center gap-1 rounded-full border border-line bg-white pr-4 pl-2.5 text-sm font-bold text-ink shadow-float focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
        >
          <BackIcon />
          直す
        </button>
      )}

      <DropCard
        displayName={displayName}
        remaining="残り 24時間"
        bodyText={body.kind === "ok" ? body.value : null}
        className="absolute inset-x-10 top-19 mx-auto max-w-sm"
      />

      <div className="absolute inset-x-4 bottom-[max(32px,env(safe-area-inset-bottom))] mx-auto flex max-w-lg flex-col items-center gap-2.5">
        {status.kind === "failed" && (
          <div id={noticeId} className="self-stretch">
            <Notice kind="error" title="Dropを置けませんでした">
              {status.message}
            </Notice>
          </div>
        )}
        {status.kind !== "failed" && blockMessage && (
          <div id={noticeId} className="self-stretch">
            <Notice kind="warning" title="いまは落とせません">
              {`${blockMessage.title}。${blockMessage.hint}`}
            </Notice>
          </div>
        )}
        <LongPressButton
          durationMs={LONG_PRESS_MS}
          disabled={block !== null}
          sending={sending}
          label={
            status.kind === "failed"
              ? "長押しで、もう一度落とす"
              : "長押しで落とす"
          }
          describedBy={
            status.kind === "failed" || blockMessage ? noticeId : undefined
          }
          onComplete={place}
          onAlternative={() => {
            if (!block && !sending) onConfirm();
          }}
        />
      </div>
    </motion.section>
  );
}

function BackIcon() {
  return (
    <svg
      width="18"
      height="18"
      viewBox="0 0 24 24"
      aria-hidden="true"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      <path d="M15 5l-7 7 7 7" />
    </svg>
  );
}
