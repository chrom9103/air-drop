"use client";

import { type ReactNode, useEffect, useId, useRef, useState } from "react";
import { buttonClassName } from "@/components/ui/class-names";
import { useNow } from "@/hooks/use-now";
import { reloadO2Tank, useO2TankState } from "@/hooks/use-o2-tank";
import { o2ButtonState, o2Failure, sendO2At } from "@/lib/drop/o2";
import type { GeoPosition } from "@/lib/geolocation/state";
import type { ActionBlock } from "@/lib/location/action-block";
import { o2Tank, TANK_TICK_MS } from "@/lib/me/tank";

// 送れたことを出しておく時間（ミリ秒。仮の値）。過ぎたら、タンクが貯まるまでの理由に戻す。
const SENT_NOTICE_MS = 3000;

type Props = {
  dropId: string;
  // 送るときの位置（地図に出している位置）。なければ null。
  position: Pick<GeoPosition, "lat" | "lng" | "accuracyM"> | null;
  // 位置の問題（lib/location/action-block.ts）。なければ null。
  block: ActionBlock | null;
  // Drop から 25m（＋誤差）以内か。分からなければ null。
  near: boolean | null;
  // 送れた。延びた後の寿命を渡す。
  onSent: (expiresAt: string) => void;
  // 404（存在しない・寿命が尽きた・非表示）。
  onGone: () => void;
  onLoginRequired: () => void;
  onOnboardingRequired: () => void;
  // 一覧の行の中に置く小さな形（高さ 36px）。ボタンと理由を別々に渡すので、呼ぶ側が置き場所を決める。
  // 理由がなければ reason は null。渡さなければ、幅いっぱいのボタンの下に理由を出す。
  compact?: (parts: { button: ReactNode; reason: ReactNode }) => ReactNode;
};

type SendStatus =
  | { kind: "idle" }
  | { kind: "sending" }
  | { kind: "sent" }
  | { kind: "failed"; message: string };

// O2 ボタン（docs/pages/README.md 3.1、visual-design.md 2.5・2.6）。Drop の中身のシート・自分の Drop・拾った Drop の一覧で共通。
// 押せないときは、ボタンを薄くして、すぐ下に理由を書く（判定は lib/drop/o2.ts）。
// 送れたら、返ってきたタンクの状態を o2Tank に入れ、延びた寿命を onSent で返す。
// 別の Drop に替わったり画面を離れたりしたら、通信を中断して結果を捨てる。
// 位置は個人情報なので、console に出さない。
export function O2Button({
  dropId,
  position,
  block,
  near,
  onSent,
  onGone,
  onLoginRequired,
  onOnboardingRequired,
  compact,
}: Props) {
  const tank = useO2TankState();
  const now = useNow(TANK_TICK_MS);
  // どの Drop の状態か。Drop が替わったら、前の状態は見ない。
  const [entry, setEntry] = useState<{ id: string; status: SendStatus }>({
    id: dropId,
    status: { kind: "idle" },
  });
  const status: SendStatus =
    entry.id === dropId ? entry.status : { kind: "idle" };
  const controllerRef = useRef<AbortController | null>(null);
  const sendingRef = useRef(false);

  // Drop が替わったり外れたりしたら、前の通信を中断する。
  useEffect(() => {
    return () => {
      controllerRef.current?.abort();
      controllerRef.current = null;
      sendingRef.current = false;
    };
  }, [dropId]);

  // 送れたことは、しばらくしたら消す。
  useEffect(() => {
    if (status.kind !== "sent") return;
    const timer = window.setTimeout(
      () => setEntry({ id: dropId, status: { kind: "idle" } }),
      SENT_NOTICE_MS,
    );
    return () => window.clearTimeout(timer);
  }, [status.kind, dropId]);

  const state = o2ButtonState({ block, near, tank, nowMs: now });
  const sending = status.kind === "sending";
  const reason = reasonOf(status, state);
  const reasonId = useId();

  async function send() {
    if (sendingRef.current || state.kind !== "ready" || !position) return;
    const id = dropId;
    const setStatus = (next: SendStatus) => setEntry({ id, status: next });
    sendingRef.current = true;
    const controller = new AbortController();
    controllerRef.current = controller;
    setStatus({ kind: "sending" });
    const outcome = await sendO2At(id, position, controller.signal);
    if (controller.signal.aborted) return;
    sendingRef.current = false;

    if (outcome.ok) {
      o2Tank.set(outcome.result.o2);
      setStatus({ kind: "sent" });
      onSent(outcome.result.expires_at);
      return;
    }
    const failure = o2Failure(outcome.code);
    switch (failure.kind) {
      case "login":
        setStatus({ kind: "idle" });
        onLoginRequired();
        return;
      case "onboarding":
        setStatus({ kind: "idle" });
        onOnboardingRequired();
        return;
      case "gone":
        setStatus({ kind: "idle" });
        onGone();
        return;
      case "message":
        setStatus({ kind: "failed", message: failure.message });
        if (failure.refreshTank) {
          reloadO2Tank(onLoginRequired, () => !controller.signal.aborted);
        }
        return;
    }
  }

  const button = (
    <button
      type="button"
      className={
        compact
          ? buttonClassName("primary-small", "shrink-0")
          : buttonClassName("primary", "w-full")
      }
      disabled={sending || state.kind !== "ready"}
      aria-busy={sending || undefined}
      aria-describedby={reason ? reasonId : undefined}
      onClick={() => void send()}
    >
      {sending ? "送っています…" : "O2を送る"}
    </button>
  );
  const reasonText = reason ? (
    <p
      id={reasonId}
      className={
        compact
          ? "m-0 text-xs text-ink-sub"
          : "m-0 text-center text-xs text-ink-sub"
      }
    >
      {reason}
    </p>
  ) : null;

  if (compact) return compact({ button, reason: reasonText });
  // 理由の有無で形を変えない（変えると、押した直後にボタンが作り直されてフォーカスが外れる）。
  return (
    <div className="flex w-full flex-col gap-2">
      {button}
      {reasonText}
    </div>
  );
}

// ボタンの下に出すもの。送れた直後はそのことを、押せなければ理由を、押せて前に失敗していればその文言を出す。
function reasonOf(status: SendStatus, state: ReturnType<typeof o2ButtonState>) {
  if (status.kind === "sent") {
    return <span role="status">O2を送りました</span>;
  }
  if (status.kind === "sending") return undefined;
  if (state.kind === "disabled") return state.reason;
  if (status.kind === "failed") {
    return (
      <span role="alert" className="text-error">
        {status.message}
      </span>
    );
  }
  return undefined;
}
