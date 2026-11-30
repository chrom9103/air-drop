// 一覧を下に引っぱって読み直す（FAm1「読み込み直しは一覧を下に引っぱる」）。距離の計算だけを持つ。
// React やブラウザに依存しないので、node のテストで確かめる。

import {
  PULL_REFRESH_MAX_PX,
  PULL_REFRESH_RESISTANCE,
  PULL_REFRESH_THRESHOLD_PX,
} from "./config";

// 指を動かした距離（下向きが正）から、一覧を下げる距離を決める。上向きは 0。
export function pullOffset(deltaY: number): number {
  if (deltaY <= 0) return 0;
  return Math.min(PULL_REFRESH_MAX_PX, deltaY * PULL_REFRESH_RESISTANCE);
}

// 指を離したときに読み直すか。
export function shouldRefresh(offset: number): boolean {
  return offset >= PULL_REFRESH_THRESHOLD_PX * PULL_REFRESH_RESISTANCE;
}
