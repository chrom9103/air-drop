// 落とす演出（C2、FE-14）の、カードとしずくの見え方（motion の animate に渡す値）。
// 動きの長さは lib/post/config.ts の値から決め、段階のタイマー（drop-motion.ts の phaseDuration）とそろえる。
// 直書きすると、config.ts を変えたときに段階が切り替わる時刻と動きの長さがずれるため。

import type { TargetAndTransition } from "motion/react";
import {
  DROP_BACK_MS,
  DROP_FALL_MS,
  DROP_HOVER_OFFSET_PX,
  DROP_LAND_MS,
  DROP_MORPH_MS,
  DROP_REDUCED_FADE_MS,
  DROP_SPLASH_MS,
} from "./config";
import type { DropMotionPhase } from "./drop-motion";

// 縮む段階の中で、不透明度は少し早く変え終える（縮む長さに対する割合。試作の 220ms・200ms ÷ 300ms）。
const CARD_FADE_RATIO = 0.73;
const DROP_APPEAR_RATIO = 0.67;

// しずくの中心の位置（落ちる場所から何 px 下か。上は負）。着地したときは、しずくの下端が矢印に届く。
// デザインキャンバス「C2 落とす演出の試作」の座標から決めた（仕様の値ではない）。
export const LAND_OFFSET_Y = -20;

function seconds(ms: number): number {
  return ms / 1000;
}

// カードの見え方。演出の間は、しずくに縮んで消える（動きを減らす設定のときは、薄く消えるだけ）。
export function cardTarget(
  phase: DropMotionPhase,
  reduced: boolean,
): TargetAndTransition {
  const visible = phase === "idle" || phase === "back";
  if (reduced) {
    return {
      opacity: visible ? 1 : 0,
      transition: { duration: seconds(DROP_REDUCED_FADE_MS), ease: "easeOut" },
    };
  }
  if (visible) {
    return {
      scale: 1,
      y: 0,
      opacity: 1,
      transition: { duration: seconds(DROP_BACK_MS), ease: "easeOut" },
    };
  }
  return {
    scale: 0.2,
    y: 40,
    opacity: 0,
    transition: {
      default: { duration: seconds(DROP_MORPH_MS), ease: [0.5, 0, 0.75, 0] },
      opacity: {
        duration: seconds(DROP_MORPH_MS * CARD_FADE_RATIO),
        ease: "easeIn",
      },
    },
  };
}

// しずくの見え方。startY はカードの中心（落ち始める位置）。
export function dropTarget(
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
          default: {
            duration: seconds(DROP_MORPH_MS),
            ease: [0.2, 0.8, 0.3, 1],
          },
          opacity: {
            duration: seconds(DROP_MORPH_MS * DROP_APPEAR_RATIO),
            ease: "easeOut",
          },
        },
      };
    case "fall":
    case "hover":
      return {
        y: -DROP_HOVER_OFFSET_PX,
        scale: 1,
        opacity: 1,
        transition: {
          duration: seconds(DROP_FALL_MS),
          ease: [0.25, 0.6, 0.35, 1],
        },
      };
    case "land":
      return {
        y: LAND_OFFSET_Y,
        scale: 1,
        opacity: 1,
        transition: {
          duration: seconds(DROP_LAND_MS),
          ease: [0.55, 0, 1, 0.45],
        },
      };
    case "splash":
    case "ripple":
    case "settle":
    case "done":
      return {
        y: LAND_OFFSET_Y,
        opacity: 0,
        transition: { duration: seconds(DROP_SPLASH_MS), ease: "easeOut" },
      };
    case "back":
      return {
        y: startY,
        scale: 1.4,
        opacity: 0,
        transition: { duration: seconds(DROP_BACK_MS), ease: [0.3, 0, 0.2, 1] },
      };
    default:
      return { y: startY, scale: 0.4, opacity: 0, transition: { duration: 0 } };
  }
}
