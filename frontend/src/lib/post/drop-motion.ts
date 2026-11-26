// 落とす演出（C2、FE-14。デザインキャンバス「C2 演出の段階とタイミング」）の段階の移り変わり。
// React やブラウザに依存しないので、node のテストで確かめる。時間を数えるのは呼び出し側（hooks/use-drop-motion.ts）。
//
// 成功：縮む → 落ちる → 止まって応答を待つ → 着地 → はじける → 波紋（粒が現れる）→ 終わり
// 失敗：応答が来たら、その時点の段階を終えてからカードに戻り、プレビューに戻る
// 動きを減らす設定：カードを消す → 応答を待つ → 粒を出す → 終わり（失敗ならカードを戻す）
// 応答は、どの段階でも届く（落ちきる前に届くこともある）。届いたら覚えておき、待つ段階に来たら先へ進む。

import {
  DROP_BACK_MS,
  DROP_FALL_MS,
  DROP_LAND_MS,
  DROP_MORPH_MS,
  DROP_REDUCED_FADE_MS,
  DROP_RIPPLE_MS,
  DROP_SPLASH_MS,
} from "./config";

export type DropMotionPhase =
  // プレビュー（押す前、または失敗してカードに戻ったあと）。
  | "idle"
  // カードがしずくに縮む。
  | "morph"
  // しずくが待つ高さまで落ちる。
  | "fall"
  // 動きを減らす設定のとき、カードを消す。
  | "fade"
  // 応答を待つ。
  | "hover"
  // 矢印まで落ちる。
  | "land"
  // 横につぶれて消える。
  | "splash"
  // 波紋が広がる。粒が届いていれば、ここで出す。
  | "ripple"
  // 波紋を出し終えて、粒が出るのを待つ。
  | "settle"
  // 動きを減らす設定のとき、粒を出す（波紋は出さない）。
  | "reveal"
  // カードに戻る。
  | "back"
  // 終わり。呼び出し側がプレビューを閉じる。
  | "done";

export type DropMotionState = {
  phase: DropMotionPhase;
  // 動きを減らす設定か。始めたときに決め、途中では変えない。
  reduced: boolean;
  response: "pending" | "ok" | "failed";
  // 新しい粒。waiting：届くのを待つ。arrived：届いたが、まだ出す段階でない。
  // showing：薄く現れている途中。settled：出し終えた、または待つのをやめた。
  grain: "waiting" | "arrived" | "showing" | "settled";
  // 応答を待つ段階で、DROP_WAIT_NOTICE_MS を過ぎたか（「置いています…」を出す）。
  slow: boolean;
};

export type DropMotionEvent =
  // 長押しが満ちた（または確かめのモーダルで「置く」）。送り始めた。
  | { type: "start"; reduced: boolean }
  // いまの段階の時間が過ぎた（phaseDuration）。
  | { type: "elapsed" }
  | { type: "succeeded" }
  | { type: "failed" }
  // 送るのをやめた（ログインや A4、入力の段階へ移る）。
  | { type: "cancel" }
  // 置いた Drop の粒が Realtime で届いた。
  | { type: "grainArrived" }
  // 粒を出し終えた（GRAIN_APPEAR_MS）。
  | { type: "grainShown" }
  // 粒が届くのを待つのをやめた（MARKER_ARRIVAL_TIMEOUT_MS）。
  | { type: "grainTimedOut" }
  // 応答を待ち始めてから DROP_WAIT_NOTICE_MS が過ぎた。
  | { type: "waitedLong" };

export const INITIAL_DROP_MOTION: DropMotionState = {
  phase: "idle",
  reduced: false,
  response: "pending",
  grain: "waiting",
  slow: false,
};

// 粒を出す段階か。
function grainPhase(phase: DropMotionPhase): boolean {
  return phase === "ripple" || phase === "settle" || phase === "reveal";
}

// 段階を移したあとに、届いていた粒を出し始め、出し終えていれば終わりにする。
function settle(state: DropMotionState): DropMotionState {
  let next = state;
  if (next.grain === "arrived" && grainPhase(next.phase)) {
    next = { ...next, grain: "showing" };
  }
  if (
    next.grain === "settled" &&
    (next.phase === "settle" || next.phase === "reveal")
  ) {
    next = { ...next, phase: "done" };
  }
  return next;
}

// 応答を待つ段階に来たとき、または待っている間に応答が来たときの行き先。
function afterWait(state: DropMotionState): DropMotionPhase {
  if (state.response === "ok") return state.reduced ? "reveal" : "land";
  if (state.response === "failed") return "back";
  return "hover";
}

export function dropMotionReducer(
  state: DropMotionState,
  event: DropMotionEvent,
): DropMotionState {
  switch (event.type) {
    case "start":
      if (state.phase !== "idle") return state;
      return {
        phase: event.reduced ? "fade" : "morph",
        reduced: event.reduced,
        response: "pending",
        grain: "waiting",
        slow: false,
      };
    case "cancel":
      return INITIAL_DROP_MOTION;
    case "succeeded":
      // 演出を始めていないとき（送っている途中に P2 を開き直したなど）は、演出なしで終える。
      if (state.phase === "idle") return { ...state, phase: "done" };
      if (state.response !== "pending") return state;
      return advanceOnResponse({ ...state, response: "ok" });
    case "failed":
      if (state.phase === "idle" || state.response !== "pending") return state;
      return advanceOnResponse({ ...state, response: "failed" });
    case "elapsed":
      return settle(elapse(state));
    case "grainArrived":
      if (state.grain !== "waiting") return state;
      return settle({ ...state, grain: "arrived" });
    case "grainShown":
      if (state.grain !== "showing") return state;
      return settle({ ...state, grain: "settled" });
    case "grainTimedOut":
      // 出している途中なら、出し終えるのを待つ。
      if (state.grain !== "waiting" && state.grain !== "arrived") return state;
      return settle({ ...state, grain: "settled" });
    case "waitedLong":
      if (state.phase !== "hover") return state;
      return { ...state, slow: true };
  }
}

// 「置いています…」を出すか。応答を待っている間だけ出す。
export function showWaitNotice(state: DropMotionState): boolean {
  return state.phase === "hover" && state.slow;
}

function advanceOnResponse(state: DropMotionState): DropMotionState {
  if (state.phase !== "hover") return state;
  return settle({ ...state, phase: afterWait(state) });
}

function elapse(state: DropMotionState): DropMotionState {
  switch (state.phase) {
    case "morph":
      return { ...state, phase: "fall" };
    case "fall":
    case "fade":
      return { ...state, phase: afterWait(state) };
    case "land":
      return { ...state, phase: "splash" };
    case "splash":
      return { ...state, phase: "ripple" };
    case "ripple":
      return { ...state, phase: "settle" };
    case "back":
      return { ...INITIAL_DROP_MOTION, response: state.response };
    default:
      return state;
  }
}

// いまの段階が何ミリ秒で終わるか。応答や粒を待つ段階は null（時間では進まない）。
export function phaseDuration(state: DropMotionState): number | null {
  switch (state.phase) {
    case "morph":
      return DROP_MORPH_MS;
    case "fall":
      return DROP_FALL_MS;
    case "fade":
      return DROP_REDUCED_FADE_MS;
    case "land":
      return DROP_LAND_MS;
    case "splash":
      return DROP_SPLASH_MS;
    case "ripple":
      return DROP_RIPPLE_MS;
    case "back":
      return state.reduced ? DROP_REDUCED_FADE_MS : DROP_BACK_MS;
    default:
      return null;
  }
}

// 演出の途中か（プレビューの操作を止め、地図を追いかけない）。
export function inFlight(state: DropMotionState): boolean {
  return state.phase !== "idle";
}
