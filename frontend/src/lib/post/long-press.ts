// 「長押しで落とす」ボタンの判定（FE-11）。React やブラウザに依存しないので、node のテストで確かめる。
//
// - 指やマウスで押したとき（pointerdown から始まる）：durationMs だけ押し続けたら onComplete。途中で離したら取り消す。
//   長押しのあとに来る click は無視する。
// - pointerdown を経ない click（キーボードの Enter・Space、読み上げ機能のダブルタップの多く）：
//   長押しができないので onAlternative（確かめのモーダルを開く）を呼ぶ。

export type LongPressCallbacks = {
  // 押し始めた（リングを満たし始める）。
  onStart: () => void;
  // 満ちる前に離した、指がそれた（リングを空に戻す）。
  onCancel: () => void;
  // 押し続けて満ちた。
  onComplete: () => void;
  // 長押しの代わりの道（pointerdown を経ない click）。
  onAlternative: () => void;
};

export type Timers = {
  set: (callback: () => void, ms: number) => unknown;
  clear: (handle: unknown) => void;
};

export type LongPress = {
  pointerDown: () => void;
  // pointerup。このあとに click が来る。
  pointerUp: () => void;
  // pointercancel・pointerleave。押している途中なら、指がそれたので、このあとに click は来ない。
  pointerCancel: () => void;
  click: () => void;
  // 押せなくなった、画面を離れたとき。押している途中なら取り消す。
  reset: () => void;
};

export function createLongPress(
  durationMs: number,
  callbacks: LongPressCallbacks,
  timers: Timers,
): LongPress {
  // idle：押していない。pressing：押している途中。done：満ちたあと（指を離すまで）。
  let state: "idle" | "pressing" | "done" = "idle";
  let timer: unknown = null;
  // 直前に pointerdown があったか。あとに来る click を、代わりの道と見分けるため。
  let pointerStarted = false;

  function stopTimer() {
    if (timer !== null) timers.clear(timer);
    timer = null;
  }

  return {
    pointerDown() {
      if (state !== "idle") return;
      pointerStarted = true;
      state = "pressing";
      callbacks.onStart();
      timer = timers.set(() => {
        timer = null;
        state = "done";
        callbacks.onComplete();
      }, durationMs);
    },
    pointerUp() {
      if (state === "pressing") {
        stopTimer();
        callbacks.onCancel();
      }
      state = "idle";
    },
    pointerCancel() {
      // 離したあと（タッチでは pointerup のあと、click より先に pointerleave が来る）は、
      // あとの click を長押しのものとして無視したいので、何もしない。
      if (state === "idle") return;
      if (state === "pressing") {
        stopTimer();
        callbacks.onCancel();
      }
      state = "idle";
      pointerStarted = false;
    },
    click() {
      if (pointerStarted) {
        // 長押し（または満ちる前に離した）のあとの click なので、何もしない。
        pointerStarted = false;
        return;
      }
      callbacks.onAlternative();
    },
    reset() {
      if (state === "pressing") {
        stopTimer();
        callbacks.onCancel();
      }
      state = "idle";
      pointerStarted = false;
    },
  };
}
