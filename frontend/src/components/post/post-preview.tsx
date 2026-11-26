"use client";

import {
  AnimatePresence,
  MotionConfig,
  motion,
  type TargetAndTransition,
  useReducedMotion,
} from "motion/react";
import { type KeyboardEvent, useEffect, useId, useRef, useState } from "react";
import { DropCard } from "@/components/drop/drop-card";
import { useMapContext } from "@/components/map/map-context";
import { Notice } from "@/components/ui/notice";
import { useDropMotion } from "@/hooks/use-drop-motion";
import { useGeolocation } from "@/hooks/use-geolocation";
import { useOnline } from "@/hooks/use-online";
import type { GeoPosition } from "@/lib/geolocation/state";
import { LOCATE_ZOOM } from "@/lib/map/config";
import { displayedPosition } from "@/lib/map/location";
import { actionBlock, actionBlockMessage } from "@/lib/location/action-block";
import { MAX_ACCURACY_M } from "@/lib/location/config";
import {
  DROP_BOB_PERIOD_MS,
  DROP_BOB_PX,
  DROP_HOVER_OFFSET_PX,
  DROP_RIPPLE_MS,
  GRAIN_APPEAR_MS,
  LONG_PRESS_MS,
  PREVIEW_ANCHOR_Y,
} from "@/lib/post/config";
import type { Draft } from "@/lib/post/draft";
import {
  type DropMotionPhase,
  type DropMotionState,
  inFlight,
  showWaitNotice,
} from "@/lib/post/drop-motion";
import { vibrateLanding } from "@/lib/post/haptics";
import { checkBody, checkHandleName } from "@/lib/post/validate";
import { LongPressButton } from "./long-press-button";

export type PlaceStatus =
  | { kind: "idle" }
  | { kind: "sending" }
  // 置けた。P2 のまま落とす演出（C2）を終えてから、onLanded で閉じる。id は置いた Drop の ID。
  | { kind: "placed"; id: string }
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
  // 置けたあと、落とす演出を終えた。呼び出し側が P2 を閉じる。
  onLanded: () => void;
};

// C1 のプレビュー（P2。デザインキャンバス「C1 プレビュー：長押しで落とす」）。
// 入力のシートとは別の全画面で、地図の上にカードを浮かせ、長押しで落とす。
// 落ちる場所（現在地）は画面の決まった位置（PREVIEW_ANCHOR_Y）に合わせて追いかけ、地図は動かせなくする。
// 置けない理由（位置・通信）があるときは、帯で理由を出して長押しを押せなくする（lib/location/action-block.ts）。
// 長押しが満ちたら、落とす演出（C2。デザインキャンバス「C2 演出の段階とタイミング」）を流す。
// 段階の移り変わりは lib/post/drop-motion.ts、時間は lib/post/config.ts（仮の値）。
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
  onLanded,
}: Omit<PostPreviewProps, "open">) {
  const geo = useGeolocation(true);
  const online = useOnline();
  const { map, campus, markers, setControlsHidden } = useMapContext();
  const reduced = useReducedMotion() ?? false;
  const { motion: drop, grainArrived } = useDropMotion(status.kind, reduced);
  const flying = inFlight(drop);
  const ref = useRef<HTMLElement>(null);
  const cardRef = useRef<HTMLDivElement>(null);
  // カードの中心が、落ちる場所（現在地）から何 px 上か（負の値）。しずくはここから落ち始める。
  const [cardOffsetY, setCardOffsetY] = useState<number | null>(null);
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
  // 送っている途中か、置けて演出を流している途中。
  const sending = status.kind === "sending" || status.kind === "placed";

  // 置いた Drop の粒。Realtime で届いたら、その位置に DOM の粒を出す（地図のレイヤーには、閉じるまで出さない）。
  // 地図は演出の間動かさないので、画面の位置は届いたときのまま使える。
  const placedMarker =
    status.kind === "placed"
      ? (markers?.find((m) => m.id === status.id) ?? null)
      : null;
  const grainPoint =
    map && placedMarker
      ? map.project([placedMarker.lng, placedMarker.lat])
      : null;
  const hasPlacedMarker = placedMarker !== null;
  useEffect(() => {
    if (hasPlacedMarker) grainArrived();
  }, [hasPlacedMarker, grainArrived]);

  // 演出を終えたら閉じてもらう。呼び出し側の関数が変わっても、1 回だけ呼ぶ。
  const onLandedRef = useRef(onLanded);
  useEffect(() => {
    onLandedRef.current = onLanded;
  }, [onLanded]);
  const done = drop.phase === "done";
  useEffect(() => {
    if (done) onLandedRef.current();
  }, [done]);

  // 着地したら（動きを減らす設定のときは、粒を出すときに）震わせる。
  const landed = drop.phase === "splash" || drop.phase === "reveal";
  useEffect(() => {
    if (landed) vibrateLanding();
  }, [landed]);

  // カードの中心と、落ちる場所の距離を測る（画面の大きさやカードの高さが変わったら測り直す）。
  useEffect(() => {
    const section = ref.current;
    const card = cardRef.current;
    if (!section || !card) return;
    const measure = () => {
      const s = section.getBoundingClientRect();
      const c = card.getBoundingClientRect();
      const anchor = s.top + s.height * PREVIEW_ANCHOR_Y;
      setCardOffsetY(c.top + c.height / 2 - anchor);
    };
    const observer = new ResizeObserver(measure);
    observer.observe(section);
    observer.observe(card);
    return () => observer.disconnect();
  }, []);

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
  // 演出の間は追いかけない（落ちる場所と粒の位置がずれないように）。
  useEffect(() => {
    if (!map || !position || flying) return;
    const height = map.getContainer().clientHeight;
    map.easeTo({
      center: [position.lng, position.lat],
      offset: [0, (PREVIEW_ANCHOR_Y - 0.5) * height],
      ...(zoomedRef.current ? {} : { zoom: LOCATE_ZOOM }),
    });
    zoomedRef.current = true;
  }, [map, position, flying]);

  const body = checkBody(draft.bodyText);
  const handle = checkHandleName(draft.handleName);
  const displayName =
    handle.kind === "ok" ? handle.value : (nickname ?? "ニックネーム");

  function place() {
    if (!position || block || sending || flying) return;
    onPlace(position);
  }

  function handleKeyDown(e: KeyboardEvent<HTMLElement>) {
    if (e.key === "Escape" && !sending && !flying) {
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

      {!sending && !flying && (
        <button
          type="button"
          onClick={onBack}
          className="absolute top-4 left-4 inline-flex h-11 cursor-pointer items-center gap-1 rounded-full border border-line bg-white pr-4 pl-2.5 text-sm font-bold text-ink shadow-float focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
        >
          <BackIcon />
          直す
        </button>
      )}

      <DropFall
        motion={drop}
        reduced={reduced}
        cardOffsetY={cardOffsetY}
        grainPoint={grainPoint}
      />

      <motion.div
        ref={cardRef}
        className="absolute inset-x-10 top-19 mx-auto max-w-sm"
        initial={false}
        animate={cardTarget(drop.phase, reduced)}
      >
        <DropCard
          displayName={displayName}
          remaining="残り 24時間"
          bodyText={body.kind === "ok" ? body.value : null}
        />
      </motion.div>

      <motion.div
        // 演出の間は隠し、触れなくする（カードに戻るときは見せる）。
        inert={flying && drop.phase !== "back"}
        initial={false}
        animate={{ opacity: flying && drop.phase !== "back" ? 0 : 1 }}
        transition={{ duration: 0.25 }}
        className="absolute inset-x-4 bottom-[max(32px,env(safe-area-inset-bottom))] mx-auto flex max-w-lg flex-col items-center gap-2.5"
      >
        {status.kind === "failed" && !flying && (
          <div id={noticeId} className="self-stretch">
            <Notice kind="error" title="Dropを置けませんでした">
              {status.message}
            </Notice>
          </div>
        )}
        {status.kind !== "failed" && !flying && blockMessage && (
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
            !flying && (status.kind === "failed" || blockMessage)
              ? noticeId
              : undefined
          }
          onComplete={place}
          onAlternative={() => {
            if (!block && !sending && !flying) onConfirm();
          }}
        />
      </motion.div>

      {showWaitNotice(drop) && (
        <p
          role="status"
          className="absolute inset-x-0 bottom-[max(40px,env(safe-area-inset-bottom))] m-0 mx-auto w-fit rounded-2xl border border-line bg-white px-4 py-1.5 text-sm font-bold whitespace-nowrap text-ink"
        >
          置いています…
        </p>
      )}
    </motion.section>
  );
}

// カードの見え方。演出の間は、しずくに縮んで消える（動きを減らす設定のときは、薄く消えるだけ）。
function cardTarget(
  phase: DropMotionPhase,
  reduced: boolean,
): TargetAndTransition {
  const visible = phase === "idle" || phase === "back";
  if (reduced) {
    return {
      opacity: visible ? 1 : 0,
      transition: { duration: 0.3, ease: "easeOut" },
    };
  }
  if (visible) {
    return {
      scale: 1,
      y: 0,
      opacity: 1,
      transition: { duration: 0.35, ease: "easeOut" },
    };
  }
  return {
    scale: 0.2,
    y: 40,
    opacity: 0,
    transition: {
      default: { duration: 0.3, ease: [0.5, 0, 0.75, 0] },
      opacity: { duration: 0.22, ease: "easeIn" },
    },
  };
}

// しずくの中心の位置（落ちる場所から何 px 下か。上は負）。着地したときは、しずくの下端が矢印に届く。
const LAND_OFFSET_Y = -20;

// しずくの見え方。startY はカードの中心（落ち始める位置）。
function dropTarget(
  phase: DropMotionPhase,
  startY: number,
): TargetAndTransition {
  switch (phase) {
    case "morph":
      return {
        y: startY,
        scale: 1,
        opacity: 1,
        transition: {
          default: { duration: 0.3, ease: [0.2, 0.8, 0.3, 1] },
          opacity: { duration: 0.2, ease: "easeOut" },
        },
      };
    case "fall":
    case "hover":
      return {
        y: -DROP_HOVER_OFFSET_PX,
        scale: 1,
        opacity: 1,
        transition: { duration: 0.45, ease: [0.25, 0.6, 0.35, 1] },
      };
    case "land":
      return {
        y: LAND_OFFSET_Y,
        scale: 1,
        opacity: 1,
        transition: { duration: 0.22, ease: [0.55, 0, 1, 0.45] },
      };
    case "splash":
    case "ripple":
    case "settle":
    case "done":
      return {
        y: LAND_OFFSET_Y,
        opacity: 0,
        transition: { duration: 0.15, ease: "easeOut" },
      };
    case "back":
      return {
        y: startY,
        scale: 1.4,
        opacity: 0,
        transition: { duration: 0.4, ease: [0.3, 0, 0.2, 1] },
      };
    default:
      return { y: startY, scale: 0.4, opacity: 0, transition: { duration: 0 } };
  }
}

type DropFallProps = {
  motion: DropMotionState;
  reduced: boolean;
  cardOffsetY: number | null;
  // 置いた粒の画面の位置（届いていなければ null）。
  grainPoint: { x: number; y: number } | null;
};

// 落ちるしずく・落ちる場所の影・波紋・新しい粒。どれも飾りなので、読み上げ機能には伝えない。
// 位置は、落ちる場所（画面の高さの PREVIEW_ANCHOR_Y。現在地の矢印がある）を基準にする。
function DropFall({
  motion: m,
  reduced,
  cardOffsetY,
  grainPoint,
}: DropFallProps) {
  const anchorTop = `${PREVIEW_ANCHOR_Y * 100}%`;
  const phase = m.phase;
  const startY = cardOffsetY ?? -DROP_HOVER_OFFSET_PX * 3;
  const rippling =
    !reduced && (phase === "ripple" || phase === "settle" || phase === "done");
  const showGrain =
    grainPoint !== null && (m.grain === "showing" || m.grain === "settled");
  // 落ちる場所の影。しずくが近づくと少し濃くし、粒になったら消す。
  const shadowOpacity =
    phase === "hover" || phase === "land"
      ? 0.2
      : rippling || phase === "reveal" || phase === "done"
        ? 0
        : 0.12;

  return (
    <div aria-hidden="true" className="pointer-events-none absolute inset-0">
      <motion.div
        className="absolute left-1/2 mt-1 h-3.5 w-12 rounded-[50%] bg-ink"
        style={{ top: anchorTop, x: "-50%", y: "-50%" }}
        initial={false}
        animate={{ opacity: shadowOpacity }}
        transition={{ duration: 0.3 }}
      />

      {rippling && (
        <>
          <Ripple top={anchorTop} width={96} height={34} border={2} delay={0} />
          <Ripple
            top={anchorTop}
            width={140}
            height={50}
            border={1.5}
            delay={0.16}
          />
        </>
      )}

      {!reduced && (
        <motion.div
          className="absolute left-1/2 -mt-[30px] h-[60px] w-[46px]"
          style={{ top: anchorTop, x: "-50%" }}
          initial={false}
          animate={dropTarget(phase, startY)}
        >
          <motion.div
            className="size-full"
            animate={
              phase === "hover"
                ? { y: [-DROP_BOB_PX, DROP_BOB_PX, -DROP_BOB_PX] }
                : { y: 0 }
            }
            transition={
              phase === "hover"
                ? {
                    duration: DROP_BOB_PERIOD_MS / 1000,
                    repeat: Infinity,
                    ease: "easeInOut",
                  }
                : { duration: 0.2 }
            }
          >
            <motion.div
              className="size-full origin-bottom"
              animate={
                phase === "splash" || phase === "ripple" || phase === "settle"
                  ? { scaleX: 1.35, scaleY: 0.55 }
                  : { scaleX: 1, scaleY: 1 }
              }
              transition={{ duration: 0.15, ease: "easeOut" }}
            >
              <svg
                width="46"
                height="60"
                viewBox="26 6 68 94"
                className="block overflow-visible drop-shadow-[0_0_10px_rgb(8_145_178/0.45)]"
              >
                <path
                  d="M60 10 C60 10 30 46 30 68 A30 30 0 0 0 90 68 C90 46 60 10 60 10 Z"
                  fill="#ffffff"
                  stroke="var(--color-drop)"
                  strokeWidth="5"
                  strokeLinejoin="round"
                />
              </svg>
            </motion.div>
          </motion.div>
        </motion.div>
      )}

      {showGrain && (
        // 新しい粒は残り 24 時間の段階（markers-layer.ts の段階 1：半径 8px・塗り 65%・縁 1.5px）。光は付かない。
        <motion.div
          className="absolute size-[19px] rounded-full border-[1.5px] border-drop bg-drop/65"
          style={{
            left: grainPoint.x,
            top: grainPoint.y,
            x: "-50%",
            y: "-50%",
          }}
          initial={{ opacity: 0, scale: 0.6 }}
          animate={{ opacity: 1, scale: 1 }}
          transition={{ duration: GRAIN_APPEAR_MS / 1000, ease: "easeOut" }}
        />
      )}
    </div>
  );
}

type RippleProps = {
  top: string;
  width: number;
  height: number;
  border: number;
  delay: number;
};

// 着地した場所に広がって消える楕円の波紋。
function Ripple({ top, width, height, border, delay }: RippleProps) {
  return (
    <motion.div
      className="absolute left-1/2 mt-0.5 rounded-[50%] border-drop"
      style={{
        top,
        width,
        height,
        borderWidth: border,
        x: "-50%",
        y: "-50%",
      }}
      initial={{ scale: 0.15, opacity: 0.7 }}
      animate={{ scale: 1, opacity: 0 }}
      transition={{
        duration: DROP_RIPPLE_MS / 1000,
        ease: [0.2, 0.6, 0.3, 1],
        delay,
      }}
    />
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
