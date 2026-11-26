import { describe, expect, it } from "vitest";
import {
  type DropMotionEvent,
  type DropMotionState,
  dropMotionReducer,
  INITIAL_DROP_MOTION,
  inFlight,
  phaseDuration,
  showWaitNotice,
} from "./drop-motion";
import {
  DROP_BACK_MS,
  DROP_FALL_MS,
  DROP_MORPH_MS,
  DROP_REDUCED_FADE_MS,
} from "./config";

function run(
  events: DropMotionEvent[],
  from: DropMotionState = INITIAL_DROP_MOTION,
): DropMotionState {
  return events.reduce(dropMotionReducer, from);
}

const start: DropMotionEvent = { type: "start", reduced: false };
const startReduced: DropMotionEvent = { type: "start", reduced: true };
const elapsed: DropMotionEvent = { type: "elapsed" };

describe("dropMotionReducer（成功）", () => {
  it("縮んで落ち、止まって応答を待つ", () => {
    expect(run([start]).phase).toBe("morph");
    expect(run([start, elapsed]).phase).toBe("fall");
    expect(run([start, elapsed, elapsed]).phase).toBe("hover");
  });

  it("待っている間に成功したら、着地・はじける・波紋と進む", () => {
    const hover = run([start, elapsed, elapsed]);
    expect(run([{ type: "succeeded" }], hover).phase).toBe("land");
    expect(run([{ type: "succeeded" }, elapsed], hover).phase).toBe("splash");
    expect(run([{ type: "succeeded" }, elapsed, elapsed], hover).phase).toBe(
      "ripple",
    );
  });

  it("落ちきる前に成功したら、落ちきってから着地する（待たない）", () => {
    const state = run([start, { type: "succeeded" }]);
    expect(state.phase).toBe("morph");
    expect(run([elapsed, elapsed], state).phase).toBe("land");
  });

  it("波紋の途中で粒が届いたら、その場で出し始め、出し終えて波紋が終われば終わる", () => {
    const ripple = run([
      start,
      elapsed,
      elapsed,
      { type: "succeeded" },
      elapsed,
      elapsed,
    ]);
    const showing = run([{ type: "grainArrived" }], ripple);
    expect(showing.grain).toBe("showing");
    const shown = run([{ type: "grainShown" }], showing);
    expect(shown.phase).toBe("ripple");
    expect(run([elapsed], shown).phase).toBe("done");
  });

  it("着地する前に粒が届いていたら、波紋の段階で出し始める", () => {
    const state = run([
      start,
      elapsed,
      elapsed,
      { type: "succeeded" },
      { type: "grainArrived" },
    ]);
    expect(state).toMatchObject({ phase: "land", grain: "arrived" });
    expect(run([elapsed, elapsed], state).grain).toBe("showing");
  });

  it("波紋が終わっても粒が来なければ待ち、待つのをやめたら終わる", () => {
    const settle = run([
      start,
      elapsed,
      elapsed,
      { type: "succeeded" },
      elapsed,
      elapsed,
      elapsed,
    ]);
    expect(settle.phase).toBe("settle");
    expect(run([{ type: "grainTimedOut" }], settle).phase).toBe("done");
  });

  it("粒を出している途中で待つ時間が過ぎても、出し終えるまで終わらない", () => {
    const settle = run([
      start,
      elapsed,
      elapsed,
      { type: "succeeded" },
      elapsed,
      elapsed,
      elapsed,
      { type: "grainArrived" },
    ]);
    const state = run([{ type: "grainTimedOut" }], settle);
    expect(state).toMatchObject({ phase: "settle", grain: "showing" });
    expect(run([{ type: "grainShown" }], state).phase).toBe("done");
  });

  it("演出を始めていないときに成功したら、演出なしで終える", () => {
    expect(run([{ type: "succeeded" }]).phase).toBe("done");
  });
});

describe("dropMotionReducer（失敗）", () => {
  it("待っている間に失敗したら、カードに戻ってからプレビューに戻る", () => {
    const hover = run([start, elapsed, elapsed]);
    const back = run([{ type: "failed" }], hover);
    expect(back.phase).toBe("back");
    expect(run([elapsed], back).phase).toBe("idle");
  });

  it("落ちきる前に失敗したら、落ちきってからカードに戻る", () => {
    const state = run([start, { type: "failed" }, elapsed]);
    expect(state.phase).toBe("fall");
    expect(run([elapsed], state).phase).toBe("back");
  });

  it("戻ったあとは、もう一度始められる", () => {
    const idle = run([start, elapsed, elapsed, { type: "failed" }, elapsed]);
    expect(run([start], idle)).toMatchObject({
      phase: "morph",
      response: "pending",
    });
  });

  it("送るのをやめたら、すぐにプレビューに戻す", () => {
    expect(run([start, elapsed, { type: "cancel" }])).toEqual(
      INITIAL_DROP_MOTION,
    );
  });
});

describe("dropMotionReducer（動きを減らす設定）", () => {
  it("カードを消して応答を待ち、成功したら粒を出して終わる（波紋なし）", () => {
    expect(run([startReduced]).phase).toBe("fade");
    const hover = run([startReduced, elapsed]);
    expect(hover.phase).toBe("hover");
    const reveal = run([{ type: "succeeded" }], hover);
    expect(reveal.phase).toBe("reveal");
    expect(
      run([{ type: "grainArrived" }, { type: "grainShown" }], reveal).phase,
    ).toBe("done");
    expect(run([{ type: "grainTimedOut" }], reveal).phase).toBe("done");
  });

  it("失敗したら、カードを戻す", () => {
    const back = run([startReduced, elapsed, { type: "failed" }]);
    expect(back.phase).toBe("back");
    expect(phaseDuration(back)).toBe(DROP_REDUCED_FADE_MS);
    expect(run([elapsed], back).phase).toBe("idle");
  });
});

describe("phaseDuration・inFlight", () => {
  it("時間で進む段階だけ長さを返す", () => {
    expect(phaseDuration(run([start]))).toBe(DROP_MORPH_MS);
    expect(phaseDuration(run([start, elapsed]))).toBe(DROP_FALL_MS);
    expect(phaseDuration(run([start, elapsed, elapsed]))).toBeNull();
    expect(
      phaseDuration(run([start, elapsed, elapsed, { type: "failed" }])),
    ).toBe(DROP_BACK_MS);
    expect(phaseDuration(INITIAL_DROP_MOTION)).toBeNull();
  });

  it("プレビューのとき以外は演出の途中", () => {
    expect(inFlight(INITIAL_DROP_MOTION)).toBe(false);
    expect(inFlight(run([start]))).toBe(true);
  });
});

describe("showWaitNotice", () => {
  it("応答を待つ段階で時間が過ぎたら出し、先へ進んだら消す", () => {
    const hover = run([start, elapsed, elapsed]);
    expect(showWaitNotice(hover)).toBe(false);
    const slow = run([{ type: "waitedLong" }], hover);
    expect(showWaitNotice(slow)).toBe(true);
    expect(showWaitNotice(run([{ type: "succeeded" }], slow))).toBe(false);
  });

  it("待つ段階の前に時間が過ぎても出さない", () => {
    expect(
      showWaitNotice(run([start, { type: "waitedLong" }, elapsed, elapsed])),
    ).toBe(false);
  });

  it("もう一度始めたら、出していた印を消す", () => {
    const failed = run([
      start,
      elapsed,
      elapsed,
      { type: "waitedLong" },
      { type: "failed" },
      elapsed,
    ]);
    expect(run([start], failed).slow).toBe(false);
  });
});
