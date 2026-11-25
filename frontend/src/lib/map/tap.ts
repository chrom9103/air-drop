// 光の粒のタップの判定（FE-07）。MapLibre に依存しないので、node のテストで確かめる。

// タップできる範囲の半分（px）。見た目の大きさとは別に、最低 44px を確保する（requirements.md 3.1）。
// タップした点を中心に、この 2 倍の四角の中にかかる粒を候補にする。
export const TAP_HALF_SIZE_PX = 22;

export type TapCandidate = { id: string; x: number; y: number };

// 候補のうち、タップした点にいちばん近い粒（画面上の中心どうしの距離）を返す。なければ null。
// 重なった所をタップしたときも、いちばん近い粒を開く（visual-design.md 3.1）。
export function nearestMarkerId(
  point: { x: number; y: number },
  candidates: readonly TapCandidate[],
): string | null {
  let best: TapCandidate | null = null;
  let bestDistance = Infinity;
  for (const c of candidates) {
    const d = (c.x - point.x) ** 2 + (c.y - point.y) ** 2;
    if (d < bestDistance) {
      best = c;
      bestDistance = d;
    }
  }
  return best?.id ?? null;
}
