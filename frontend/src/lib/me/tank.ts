// O2 タンク（FE-08、docs/requirements.md 3.2、docs/design/visual-design.md §4）。
// 水位の計算と、タンクの状態を持つストア。React に依存しないので、node のテストで確かめる。
// フックは src/hooks/use-o2-tank.ts、表示は src/components/map/o2-tank.tsx。
//
// 水位は、サーバーが返す満タンの時刻（ready_at）と端末の時計の差から計算する。
// 端末の時計がずれていると、見た目の満タンと実際に送れる時刻もずれる。補正はしない
// （最終的な判定はサーバーが行い、満タンでなければ 409 tank_not_full を返す。画面に出すのは O2 ボタンのタスク FE-10）。

import type { MeO2State } from "../api/generated/models";

export type O2Tank = MeO2State;

// 空から満タンまでにかかる時間（ミリ秒）。requirements.md の「1時間で0%から100%まで貯まる」。
// backend の profile.TankRefill と同じ値にする。
export const TANK_REFILL_MS = 60 * 60 * 1000;

// 水位を計算し直す間隔（ミリ秒。仮の値）。水位は 1 時間で 62px 上がるので、1px 動くのに約 58 秒かかる。
// 満タンになってから光るまでの遅れも、この間隔までに収まる。
export const TANK_TICK_MS = 10_000;

// 水位（0〜1）。満タンなら 1。
// ready_at を読めないときは、ready（サーバーが満タンと判定したか）だけで決める。
export function tankLevel(tank: O2Tank, nowMs: number): number {
  if (tank.ready || tank.ready_at === null) return 1;
  const readyAt = Date.parse(tank.ready_at);
  if (Number.isNaN(readyAt)) return 0;
  const level = 1 - (readyAt - nowMs) / TANK_REFILL_MS;
  return Math.min(1, Math.max(0, level));
}

export type TankStore = {
  getSnapshot: () => O2Tank | null;
  subscribe: (listener: () => void) => () => void;
  // O2 を送った後など、新しい状態を入れる（O2 ボタン（FE-10）は POST /v1/drops/{id}/o2 の o2 を入れる）。
  set: (tank: O2Tank) => void;
  // 読み込みを始めたときの印。読み終えたら、この印で setIfUnchanged を呼ぶ。
  mark: () => number;
  // 印をつけてから誰も set していなければ入れる。
  // GET /v1/me の途中で O2 を送ったとき、古い応答で新しい状態を上書きしないため。
  setIfUnchanged: (tank: O2Tank, mark: number) => void;
  clear: () => void;
};

// useSyncExternalStore で使えるよう、変わらないあいだは同じオブジェクトを返す。
export function createTankStore(): TankStore {
  let tank: O2Tank | null = null;
  let version = 0;
  const listeners = new Set<() => void>();

  function set(next: O2Tank | null) {
    version += 1;
    if (
      next === tank ||
      (next !== null &&
        tank !== null &&
        next.ready === tank.ready &&
        next.ready_at === tank.ready_at)
    ) {
      return;
    }
    tank = next;
    for (const listener of listeners) listener();
  }

  return {
    getSnapshot: () => tank,
    subscribe: (listener) => {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    set: (next) => set(next),
    mark: () => version,
    setIfUnchanged: (next, mark) => {
      if (mark === version) set(next);
    },
    clear: () => set(null),
  };
}

// ページ全体で 1 つだけ持つ。
export const o2Tank = createTankStore();
