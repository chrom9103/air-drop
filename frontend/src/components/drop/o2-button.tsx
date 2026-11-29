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

export type O2SendOptions = {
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
};

type SendStatus =
  | { kind: "idle" }
  | { kind: "sending" }
  | { kind: "sent" }
  | { kind: "failed"; message: string };

export type O2Sender = {
  // 押せないか（押せない理由があるか、送っている途中）。
  disabled: boolean;
  // 送っている途中か。
  busy: boolean;
  // ボタンの下に出すもの（送れた・押せない理由・失敗の文言）。なければ undefined。
  reason: ReactNode;
  send: () => void;
};

// O2 を送る処理（docs/pages/README.md 3.1）。押せるかの判定（lib/drop/o2.ts）と、送ったあとの状態を持つ。
// 見た目は持たない。幅いっぱいの形は O2Button、一覧の行の中では O2SendButton と O2Reason を、呼ぶ側が並べる。
// 送れたら、返ってきたタンクの状態を o2Tank に入れ、延びた寿命を onSent で返す。
// 別の Drop に替わったり画面を離れたりしたら、通信を中断して結果を捨てる。
// 位置は個人情報なので、console に出さない。
export function useO2Sender({
  dropId,
  position,
  block,
  near,
  onSent,
  onGone,
  onLoginRequired,
  onOnboardingRequired,
}: O2SendOptions): O2Sender {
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

  return {
    disabled: sending || state.kind !== "ready",
    busy: sending,
    reason: reasonOf(status, state),
    send: () => void send(),
  };
}

type ButtonProps = {
  sender: O2Sender;
  // 理由を出す要素の ID（aria-describedby で結ぶ）。
  reasonId: string;
  // small：一覧の行の中に置く高さ 36px の形。inline：幅を文字に合わせる形（最小 168px。B4 の下の行）。
  size?: "default" | "small" | "inline";
};

// O2 を送るボタン。理由は別に O2Reason で出す（置き場所は呼ぶ側が決める）。
export function O2SendButton({
  sender,
  reasonId,
  size = "default",
}: ButtonProps) {
  return (
    <button
      type="button"
      className={
        size === "small"
          ? buttonClassName("primary-small", "shrink-0")
          : size === "inline"
            ? buttonClassName("primary", "min-w-[168px] px-7")
            : buttonClassName("primary", "w-full")
      }
      disabled={sender.disabled}
      aria-busy={sender.busy || undefined}
      aria-describedby={sender.reason ? reasonId : undefined}
      onClick={sender.send}
    >
      {sender.busy ? "送っています…" : "O2を送る"}
    </button>
  );
}

// ボタンの下に出す理由。なければ何も出さない。
export function O2Reason({
  sender,
  id,
  className = "m-0 text-xs text-ink-sub",
}: {
  sender: O2Sender;
  id: string;
  className?: string;
}) {
  if (!sender.reason) return null;
  return (
    <p id={id} className={className}>
      {sender.reason}
    </p>
  );
}

// O2 ボタン（visual-design.md 2.5・2.6）。Drop の中身のシートで使う。
// 左に幅を文字に合わせたボタン（最小 168px）、右に trailing（通報の旗）を置き、理由は行の下に左寄せで書く
// （デザインキャンバス「B4 O2 と通報の旗を 1 行に」）。
// 理由の有無で形を変えない（変えると、押した直後にボタンが作り直されてフォーカスが外れる）。
export function O2Button({
  trailing,
  ...props
}: O2SendOptions & { trailing?: ReactNode }) {
  const sender = useO2Sender(props);
  const reasonId = useId();
  return (
    <div className="flex w-full flex-col gap-2">
      <div className="flex items-center justify-between gap-3">
        <O2SendButton sender={sender} reasonId={reasonId} size="inline" />
        {trailing}
      </div>
      <O2Reason
        sender={sender}
        id={reasonId}
        className="m-0 text-xs leading-[1.6] text-ink-sub"
      />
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
