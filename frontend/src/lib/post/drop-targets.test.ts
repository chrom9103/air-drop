import type { TargetAndTransition } from "motion/react";
import { describe, expect, it } from "vitest";
import { DROP_SPLASH_MS } from "./config";
import {
  type DropMotionPhase,
  type DropMotionState,
  INITIAL_DROP_MOTION,
  phaseDuration,
} from "./drop-motion";
import { cardTarget, dropTarget } from "./drop-targets";

// 動きの長さ（ミリ秒）。default があればそれ（位置・大きさの動き）を見る。
function durationMs(target: TargetAndTransition): number | undefined {
  const t = target.transition as
    { duration?: number; default?: { duration?: number } } | undefined;
  const seconds = t?.default?.duration ?? t?.duration;
  return seconds === undefined ? undefined : Math.round(seconds * 1000);
}

function state(phase: DropMotionPhase, reduced = false): DropMotionState {
  return { ...INITIAL_DROP_MOTION, phase, reduced };
}

describe("動きの長さと、段階のタイマーがそろっている", () => {
  it.each(["morph", "fall", "land", "splash", "back"] as const)(
    "しずく：%s",
    (phase) => {
      expect(durationMs(dropTarget(phase, -200))).toBe(
        phaseDuration(state(phase)),
      );
    },
  );

  it("カード：縮む・戻る", () => {
    expect(durationMs(cardTarget("morph", false))).toBe(
      phaseDuration(state("morph")),
    );
    expect(durationMs(cardTarget("back", false))).toBe(
      phaseDuration(state("back")),
    );
  });

  it("カード：動きを減らす設定で消す・戻す", () => {
    expect(durationMs(cardTarget("fade", true))).toBe(
      phaseDuration(state("fade", true)),
    );
    expect(durationMs(cardTarget("back", true))).toBe(
      phaseDuration(state("back", true)),
    );
  });

  it("はじけたあとは、はじける長さで消える", () => {
    expect(durationMs(dropTarget("ripple", -200))).toBe(DROP_SPLASH_MS);
  });
});

describe("見え方", () => {
  it("プレビューと戻るときはカードを見せ、演出の間は隠す", () => {
    expect(cardTarget("idle", false).opacity).toBe(1);
    expect(cardTarget("back", false).opacity).toBe(1);
    expect(cardTarget("hover", false).opacity).toBe(0);
    expect(cardTarget("hover", true)).not.toHaveProperty("scale");
  });

  it("しずくはカードの中心から現れ、戻るときもそこへ戻る", () => {
    expect(dropTarget("morph", -200).y).toBe(-200);
    expect(dropTarget("back", -200).y).toBe(-200);
    expect(dropTarget("idle", -200).opacity).toBe(0);
  });
});
