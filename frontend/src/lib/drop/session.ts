// ?drop=<id> のシート（B2〜B4）の状態と、その移り変わり（FE-09）。
// 通信の中断や読み直しが絡むので、React の外のストアにして useSyncExternalStore で読む。
// 通信の関数は引数で受けるので、node のテストで確かめられる。
// 中身・署名付き URL・位置は個人情報なので、console に出さない（docs/logging-and-errors.md）。

import type { GeoPosition } from "@/lib/geolocation/state";
import { type DropOutcome, type DropView, dropFailure } from "./api";
import type { NotCaughtView, OpenPlan } from "./open";

export type DropPhase =
  // GET や位置を待っている。
  | { kind: "checking" }
  // 拾っている途中（B3）。
  | { kind: "catching" }
  // 中身（B4）。justCaught は、拾った直後か（演出を挟む）。
  | { kind: "content"; drop: DropView; justCaught: boolean }
  // 拾っていない他人の Drop。view で、遠い（B2）・拾えない理由・位置がないを分ける。
  // message は、サーバーに断られたときの文言（out_of_range・low_accuracy など）。
  | {
      kind: "not_caught";
      view: Exclude<NotCaughtView, "gone">;
      message?: string;
    }
  // 存在しない・寿命が尽きた・非表示（区別しない）。
  | { kind: "gone" }
  // 429・500・通信の失敗。retry で、どちらをやり直すかを決める。
  | { kind: "failed"; message: string; retry: "catch" | "fetch" };

export type DropSessionState = { id: string; phase: DropPhase } | null;

type Position = Pick<GeoPosition, "lat" | "lng" | "accuracyM">;

export type DropSessionDeps = {
  catchDrop: (
    id: string,
    position: Position,
    signal: AbortSignal,
  ) => Promise<DropOutcome>;
  fetchDrop: (id: string, signal: AbortSignal) => Promise<DropOutcome>;
  onLoginRequired: () => void;
  onOnboardingRequired: () => void;
};

export type DropSession = {
  getSnapshot: () => DropSessionState;
  subscribe: (listener: () => void) => () => void;
  // id を開く。plan は planOpen の結果（wait 以外）。position は拾うときの位置。
  start: (
    id: string,
    plan: Exclude<OpenPlan, { kind: "wait" }>,
    position: Position | null,
  ) => void;
  // 「拾う」「もう一度拾う」。
  catchNow: (position: Position) => void;
  // 「もう一度試す」（失敗の状態から）。
  retry: (position: Position | null) => void;
  // 中身を読み直す（署名付き URL の期限が切れたとき）。失敗しても、いまの表示のまま。404 なら溶けた状態にする。
  refresh: () => void;
  // 開いている途中で寿命が尽きた。
  expire: () => void;
  // O2 を送って寿命が延びた。id の中身を開いているときだけ書き換える。
  extend: (id: string, expiresAt: string) => void;
  // 通報した（409 already_reported も）。id の中身を開いているときだけ、旗を塗りにする（is_reported）。
  markReported: (id: string) => void;
  // 閉じた。通信を中断して、状態を消す。
  reset: () => void;
};

export function createDropSession(deps: DropSessionDeps): DropSession {
  let state: DropSessionState = null;
  let controller: AbortController | null = null;
  // GET が 404 だったときに出すもの（start で受け取った plan による）。
  let notCaught: NotCaughtView = "far";
  const listeners = new Set<() => void>();

  function set(next: DropSessionState) {
    state = next;
    for (const listener of listeners) listener();
  }

  function setPhase(id: string, phase: DropPhase) {
    if (state?.id !== id) return;
    set({ id, phase });
  }

  // 通信を中断して、状態を消す。
  function clear() {
    controller?.abort();
    controller = null;
    if (state !== null) set(null);
  }

  // ログインや A4 に移るときは、状態を消してから呼ぶ。
  // 消さないと、A4 から地図に戻ったときに同じ id の古い状態（確かめ中など）のまま止まり、
  // ログインに戻ったときには、前の人の中身（本文・署名付き URL）がメモリに残るため。
  function leaveToLogin() {
    clear();
    deps.onLoginRequired();
  }

  function leaveToOnboarding() {
    clear();
    deps.onOnboardingRequired();
  }

  // 前の通信を中断し、新しい signal を返す。
  function renew(): AbortSignal {
    controller?.abort();
    controller = new AbortController();
    return controller.signal;
  }

  function notCaughtPhase(message?: string): DropPhase {
    if (notCaught === "gone") return { kind: "gone" };
    return message === undefined
      ? { kind: "not_caught", view: notCaught }
      : { kind: "not_caught", view: notCaught, message };
  }

  function runCatch(id: string, position: Position) {
    const signal = renew();
    setPhase(id, { kind: "catching" });
    void deps.catchDrop(id, position, signal).then((outcome) => {
      if (signal.aborted) return;
      if (outcome.ok) {
        setPhase(id, { kind: "content", drop: outcome.drop, justCaught: true });
        return;
      }
      const failure = dropFailure(outcome.code);
      switch (failure.kind) {
        case "login":
          leaveToLogin();
          return;
        case "onboarding":
          leaveToOnboarding();
          return;
        case "gone":
          setPhase(id, { kind: "gone" });
          return;
        case "far":
          setPhase(id, {
            kind: "not_caught",
            view: "far",
            message: "近くに行くと拾えます",
          });
          return;
        case "blocked":
          setPhase(id, {
            kind: "not_caught",
            view: "blocked",
            message: failure.message,
          });
          return;
        case "retry":
          setPhase(id, {
            kind: "failed",
            message: failure.message,
            retry: "catch",
          });
          return;
      }
    });
  }

  // GET で中身を読む。quiet なら、読んでいる間も失敗したときも、いまの表示のまま（読み直し用）。
  function runFetch(id: string, quiet: boolean) {
    const signal = renew();
    if (!quiet) setPhase(id, { kind: "checking" });
    void deps.fetchDrop(id, signal).then((outcome) => {
      if (signal.aborted) return;
      if (outcome.ok) {
        setPhase(id, {
          kind: "content",
          drop: outcome.drop,
          justCaught: false,
        });
        return;
      }
      const failure = dropFailure(outcome.code);
      switch (failure.kind) {
        case "login":
          leaveToLogin();
          return;
        case "onboarding":
          leaveToOnboarding();
          return;
        case "gone":
          setPhase(id, quiet ? { kind: "gone" } : notCaughtPhase());
          return;
        default:
          if (quiet) return;
          setPhase(id, {
            kind: "failed",
            message:
              failure.kind === "retry" || failure.kind === "blocked"
                ? failure.message
                : "少し待ってから試してください",
            retry: "fetch",
          });
      }
    });
  }

  return {
    getSnapshot: () => state,
    subscribe: (listener) => {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    start(id, plan, position) {
      set({ id, phase: { kind: "checking" } });
      if (plan.kind === "catch" && position) {
        notCaught = "far";
        runCatch(id, position);
        return;
      }
      notCaught = plan.kind === "fetch" ? plan.notCaught : "far";
      runFetch(id, false);
    },
    catchNow(position) {
      if (!state) return;
      runCatch(state.id, position);
    },
    retry(position) {
      if (!state || state.phase.kind !== "failed") return;
      if (state.phase.retry === "catch" && position) {
        runCatch(state.id, position);
      } else {
        runFetch(state.id, false);
      }
    },
    refresh() {
      if (!state || state.phase.kind !== "content") return;
      runFetch(state.id, true);
    },
    expire() {
      if (!state || state.phase.kind !== "content") return;
      set({ id: state.id, phase: { kind: "gone" } });
    },
    extend(id, expiresAt) {
      if (!state || state.id !== id || state.phase.kind !== "content") return;
      set({
        id,
        phase: {
          ...state.phase,
          drop: { ...state.phase.drop, expires_at: expiresAt },
        },
      });
    },
    markReported(id) {
      if (!state || state.id !== id || state.phase.kind !== "content") return;
      set({
        id,
        phase: {
          ...state.phase,
          drop: { ...state.phase.drop, is_reported: true },
        },
      });
    },
    reset: clear,
  };
}
