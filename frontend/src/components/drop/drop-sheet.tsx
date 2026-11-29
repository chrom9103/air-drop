"use client";

import { AnimatePresence, motion } from "motion/react";
import { useEffect, useRef, useSyncExternalStore } from "react";
import { useMapContext } from "@/components/map/map-context";
import { Button } from "@/components/ui/button";
import { FlagIcon } from "@/components/ui/icons";
import { Notice } from "@/components/ui/notice";
import { Sheet } from "@/components/ui/sheet";
import { Toast } from "@/components/ui/toast";
import { useGeolocation } from "@/hooks/use-geolocation";
import { useNow } from "@/hooks/use-now";
import { useOnline } from "@/hooks/use-online";
import { useTimedMessage } from "@/hooks/use-timed-message";
import { catchDropAt, fetchDrop } from "@/lib/drop/api";
import {
  type NotCaughtLive,
  notCaughtTitle,
  notCaughtView,
} from "@/lib/drop/not-caught";
import { planOpen } from "@/lib/drop/open";
import { remainingLabel } from "@/lib/drop/remaining";
import { REPORTED_NOTICE_MS } from "@/lib/drop/report";
import { createDropSession, type DropPhase } from "@/lib/drop/session";
import type { GeoPosition } from "@/lib/geolocation/state";
import {
  type ActionBlock,
  actionBlock,
  actionBlockMessage,
} from "@/lib/location/action-block";
import { MAX_ACCURACY_M } from "@/lib/location/config";
import { MARKER_TICK_MS } from "@/lib/map/config";
import {
  bearingDeg,
  compass8,
  distanceLabel,
  distanceM,
  isWithinCatchRange,
  type LatLng,
} from "@/lib/map/geo";
import { displayedPosition } from "@/lib/map/location";
import type { DropMarker } from "@/lib/map/markers";
import { DropContent } from "./drop-content";
import { O2Button } from "./o2-button";
import { ReportSheet } from "./report-sheet";

// 401・403 のときの呼び出し先。シートが開くたびに、最新のものに差し替える。
const handlers = {
  onLoginRequired: () => {},
  onOnboardingRequired: () => {},
};

// ページ全体で 1 つだけ持つ（lib/drop/session.ts）。
const session = createDropSession({
  catchDrop: catchDropAt,
  fetchDrop,
  onLoginRequired: () => handlers.onLoginRequired(),
  onOnboardingRequired: () => handlers.onOnboardingRequired(),
});

function getServerSnapshot() {
  return null;
}

type Props = {
  // 開いている粒（?drop=<id>）。閉じていれば null。
  id: string | null;
  onClose: () => void;
  // 通報のシート（?confirm=report）を開いているか。
  reportOpen: boolean;
  onOpenReport: () => void;
  // 通報のシートを閉じる（?confirm=report を閉じる）。
  onCloseReport: () => void;
  onLoginRequired: () => void;
  onOnboardingRequired: () => void;
};

// ?drop=<id> のシート（B2〜B4、docs/pages/map.md）。中身を状態で切り替える。
// 開いたら planOpen（lib/drop/open.ts）で、拾う（catch）か GET で確かめるかを決める。
// - 25m（＋誤差）以内で拾えない理由がなければ、拾う（B3）。成功したら中身（B4）。
// - それ以外は GET。200 なら中身、404 なら遠い（B2）・拾えない理由・位置がない・溶けた。
// 距離と方角、拾えるかは、位置が変わるたびに計算し直す。範囲に入っても自動では拾わず、「拾う」を出す。
// シートなので地図はさわれたまま。別の粒をタップしたら、その粒に切り替わる。
export function DropSheet({
  id,
  onClose,
  reportOpen,
  onOpenReport,
  onCloseReport,
  onLoginRequired,
  onOnboardingRequired,
}: Props) {
  const state = useSyncExternalStore(
    session.subscribe,
    session.getSnapshot,
    getServerSnapshot,
  );
  const geo = useGeolocation(id !== null);
  const online = useOnline();
  const { campus, markers } = useMapContext();
  const now = useNow(MARKER_TICK_MS);

  const position = displayedPosition(geo);
  const block = actionBlock({
    geo,
    campus,
    online,
    maxAccuracyM: MAX_ACCURACY_M,
  });
  const plan = id ? planOpen({ markers, id, position, block }) : null;

  useEffect(() => {
    handlers.onLoginRequired = onLoginRequired;
    handlers.onOnboardingRequired = onOnboardingRequired;
  }, [onLoginRequired, onOnboardingRequired]);

  // 外れたら（ログインや A4 に移ったとき）、状態を消す。
  // 消さないと、A4 から地図に戻ったときに同じ id の古い状態のまま止まり、
  // ログインに戻ったときには、前の人の中身（本文・署名付き URL）がメモリに残るため。
  useEffect(() => () => session.reset(), []);

  // 開いた粒が変わったら、始め直す。粒の一覧を読み終えるまでは待つ。
  useEffect(() => {
    if (id === null) {
      session.reset();
      return;
    }
    if (session.getSnapshot()?.id === id) return;
    if (!plan || plan.kind === "wait") return;
    session.start(id, plan, position);
  }, [id, plan, position]);

  // 開いている途中で寿命が尽きたら、溶けた状態にする。
  const phase: DropPhase =
    state && state.id === id ? state.phase : { kind: "checking" };
  const expired =
    phase.kind === "content" &&
    remainingLabel(Date.parse(phase.drop.expires_at), now) === null;
  useEffect(() => {
    if (expired) session.expire();
  }, [expired]);

  const marker = markers?.find((m) => m.id === id) ?? null;

  // 通報のシートは、通報できる中身（他人の、まだ通報していない Drop）を開いているときだけ出す（FE-19）。
  const reportable =
    phase.kind === "content" && !phase.drop.is_mine && !phase.drop.is_reported;
  const [reportNotice, showReportNotice] = useTimedMessage(REPORTED_NOTICE_MS);

  // 通報できない状態で ?confirm=report が開いていたら（溶けた・通報済み・進むボタンなど）、閉じる。
  // 中身を読み終えるまでは待つ。
  const reportStale =
    reportOpen &&
    phase.kind !== "checking" &&
    phase.kind !== "catching" &&
    !reportable;
  // 閉じるのは、通報できなくなったときに 1 回だけ（呼び出し側の関数が描くたびに変わっても、重ねて閉じない）。
  const closeReportRef = useRef(onCloseReport);
  useEffect(() => {
    closeReportRef.current = onCloseReport;
  }, [onCloseReport]);
  useEffect(() => {
    if (reportStale) closeReportRef.current();
  }, [reportStale]);

  return (
    <>
      <Sheet
        open={id !== null}
        onClose={onClose}
        title={titleOf(phase, notCaughtView(marker, position, block))}
        description={
          phase.kind === "content"
            ? (remainingLabel(Date.parse(phase.drop.expires_at), now) ??
              undefined)
            : undefined
        }
      >
        <AnimatePresence mode="wait" initial={false}>
          <motion.div
            key={phase.kind === "content" ? "content" : phase.kind}
            initial={
              phase.kind === "content" && phase.justCaught
                ? { opacity: 0, scale: 0.96 }
                : { opacity: 0 }
            }
            animate={{ opacity: 1, scale: 1 }}
            exit={
              phase.kind === "catching"
                ? { opacity: 0, scale: 1.6 }
                : { opacity: 0 }
            }
            transition={{ duration: 0.2 }}
            className="flex flex-col gap-4"
          >
            <PhaseBody
              phase={phase}
              marker={marker}
              position={position}
              block={block}
              onOpenReport={onOpenReport}
              onLoginRequired={onLoginRequired}
              onOnboardingRequired={onOnboardingRequired}
            />
          </motion.div>
        </AnimatePresence>
      </Sheet>
      <ReportSheet
        open={id !== null && reportOpen && reportable}
        dropId={phase.kind === "content" ? phase.drop.id : null}
        onClose={onCloseReport}
        onResult={(result) => {
          switch (result.kind) {
            case "reported":
              // 成功と 409 already_reported。シートを閉じて B4 に戻り、旗を塗りにする。
              if (phase.kind === "content") session.markReported(phase.drop.id);
              onCloseReport();
              showReportNotice(result.message);
              return;
            case "gone":
              onCloseReport();
              session.expire();
              return;
            case "login":
              session.reset();
              onLoginRequired();
              return;
            case "onboarding":
              session.reset();
              onOnboardingRequired();
              return;
          }
        }}
      />
      {/* 通報の知らせは、B4 の下の O2 ボタンと旗を隠さないよう、画面の上に出す。 */}
      <Toast message={reportNotice} placement="top" />
    </>
  );
}

// 見出し（案）。中身なら表示名（デザインキャンバス「シート（B4 の例）」）。
// 拾っていない Drop は、本文と同じく、いまの粒・位置・理由から決める（lib/drop/not-caught.ts）。
function titleOf(phase: DropPhase, live: NotCaughtLive): string {
  switch (phase.kind) {
    case "content":
      return phase.drop.display_name;
    case "not_caught":
      return notCaughtTitle(live);
    default:
      return "Drop";
  }
}

function PhaseBody({
  phase,
  marker,
  position,
  block,
  onOpenReport,
  onLoginRequired,
  onOnboardingRequired,
}: {
  phase: DropPhase;
  marker: DropMarker | null;
  position: GeoPosition | null;
  block: ActionBlock | null;
  onOpenReport: () => void;
  onLoginRequired: () => void;
  onOnboardingRequired: () => void;
}) {
  switch (phase.kind) {
    case "checking":
      return <Status>確かめています…</Status>;
    case "catching":
      return <Catching />;
    case "content":
      return (
        <>
          <DropContent
            key={phase.drop.id}
            drop={phase.drop}
            onMediaError={() => session.refresh()}
          />
          {/* O2 ボタン（FE-10）。25m 以内かは、光の粒の位置（ぼかした位置）で見る。最終的な判定はサーバー。
              同じ行の右に通報の旗（FE-19）。自分の Drop には出さない。 */}
          <O2Button
            trailing={
              phase.drop.is_mine ? null : (
                <ReportFlag
                  reported={phase.drop.is_reported}
                  onClick={onOpenReport}
                />
              )
            }
            key={`o2-${phase.drop.id}`}
            dropId={phase.drop.id}
            position={position}
            block={block}
            near={
              marker && position
                ? isWithinCatchRange(
                    distanceM(position, marker),
                    position.accuracyM,
                  )
                : null
            }
            onSent={(expiresAt) => session.extend(phase.drop.id, expiresAt)}
            onGone={() => session.expire()}
            onLoginRequired={() => {
              session.reset();
              onLoginRequired();
            }}
            onOnboardingRequired={() => {
              session.reset();
              onOnboardingRequired();
            }}
          />
        </>
      );
    case "gone":
      return <Status>このDropは空気に溶けました</Status>;
    case "failed":
      return (
        <>
          <Notice
            kind="error"
            title={
              phase.retry === "catch"
                ? "拾えませんでした"
                : "読み込めませんでした"
            }
          >
            {phase.message}
          </Notice>
          <Button className="w-full" onClick={() => session.retry(position)}>
            もう一度試す
          </Button>
        </>
      );
    case "not_caught":
      return (
        <NotCaught
          message={phase.message}
          marker={marker}
          position={position}
          block={block}
        />
      );
  }
}

// 拾っていない他人の Drop（B2・拾えない理由・位置がない）。
// 位置が変わるたびに計算し直し、拾えるようになったら「拾う」を出す（自動では拾わない）。
// 見出しと同じく notCaughtView から作る。
function NotCaught({
  message,
  marker,
  position,
  block,
}: {
  message?: string;
  marker: DropMarker | null;
  position: GeoPosition | null;
  block: ActionBlock | null;
}) {
  const live = notCaughtView(marker, position, block);
  if (live.kind === "gone") {
    return <Status>このDropは空気に溶けました</Status>;
  }
  const blockMessage =
    live.kind === "blocked" ? actionBlockMessage(live.block, "catch") : null;

  return (
    <>
      {message && (
        <Notice kind="error" title="拾えませんでした">
          {message}
        </Notice>
      )}
      {live.kind === "far" && (
        <Direction from={live.position} to={live.marker} />
      )}
      {blockMessage && (
        <Notice kind="warning" title={blockMessage.title}>
          {blockMessage.hint}
        </Notice>
      )}
      {live.kind === "no_position" && (
        <Status>現在地が分かると、距離と方角が出ます</Status>
      )}
      {live.kind === "catchable" && (
        <Button
          className="w-full"
          onClick={() => session.catchNow(live.position)}
        >
          {message ? "もう一度拾う" : "拾う"}
        </Button>
      )}
    </>
  );
}

// B2：おおよその距離と方角。地図は北が上で固定なので、方位に合わせて矢印を回す。中身や残り寿命は出さない。
function Direction({ from, to }: { from: LatLng; to: LatLng }) {
  const bearing = bearingDeg(from, to);
  return (
    <div className="flex flex-col items-center gap-2 py-2">
      <svg
        width="40"
        height="40"
        viewBox="0 0 24 24"
        aria-hidden="true"
        fill="none"
        stroke="var(--color-primary)"
        strokeWidth="2"
        strokeLinecap="round"
        strokeLinejoin="round"
        style={{ transform: `rotate(${bearing}deg)` }}
      >
        <path d="M12 19V5M6 11l6-6 6 6" />
      </svg>
      <p className="m-0 text-lg font-bold">
        {compass8(bearing)}へ {distanceLabel(distanceM(from, to))}
      </p>
      <p className="m-0 text-[13px] text-ink-sub">近くに行くと拾えます</p>
    </div>
  );
}

// 拾う演出（簡易版）。粒の形を脈打たせる。成功したら大きくなって消え、中身が出る（DropSheet の exit）。
// 動きを減らす設定のときは動かさない（Sheet の MotionConfig）。
function Catching() {
  return (
    <div className="flex flex-col items-center gap-3 py-6">
      <motion.div
        aria-hidden="true"
        className="size-8 rounded-full border-[1.5px] border-drop bg-drop/65"
        animate={{ scale: [1, 1.15, 1] }}
        transition={{ duration: 0.8, repeat: Infinity, ease: "easeInOut" }}
      />
      <p role="status" className="m-0 text-sm font-bold">
        拾っています…
      </p>
    </div>
  );
}

// 通報の旗のボタン（デザインキャンバス「通報の状態とエラー」）。直径 48px の丸で、文字は出さない。
// 通報済みなら塗りの旗にして押せなくする（押せないボタンの 40% にはせず、塗りで通報済みと分かるようにする）。
function ReportFlag({
  reported,
  onClick,
}: {
  reported: boolean;
  onClick: () => void;
}) {
  return (
    <button
      type="button"
      disabled={reported}
      aria-label={reported ? "通報済み" : "このDropを通報する"}
      onClick={onClick}
      className={
        reported
          ? "flex size-12 shrink-0 items-center justify-center rounded-full border border-line bg-muted text-ink-sub"
          : "flex size-12 shrink-0 cursor-pointer items-center justify-center rounded-full border border-line bg-white text-ink-sub focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
      }
    >
      <FlagIcon filled={reported} />
    </button>
  );
}

function Status({ children }: { children: string }) {
  return (
    <p role="status" className="m-0 py-4 text-center text-sm text-ink-sub">
      {children}
    </p>
  );
}
