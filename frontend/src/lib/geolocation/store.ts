// 現在地の監視を 1 つにまとめるストア。
// 地図・状態の表示・投稿などが同時に現在地を使っても、watchPosition は 1 本だけ走らせ、
// すべての画面に同じ状態を配る。React に依存しないので、フックから useSyncExternalStore で読む。
// 位置は個人情報なので、console や localStorage に出さない（docs/logging-and-errors.md）。

import {
  type GeolocationState,
  toErrorState,
  toReadyState,
  WATCH_OPTIONS,
} from "./state";

export type GeolocationLike = Pick<Geolocation, "watchPosition" | "clearWatch">;

export type GeolocationStore = {
  getSnapshot: () => GeolocationState;
  subscribe: (listener: () => void) => () => void;
  // 監視を使い始める。返り値の関数で使い終わりを伝える。
  // 使っている画面が 1 つ以上のあいだだけ監視する。
  acquire: () => () => void;
};

const LOCATING: GeolocationState = { status: "locating" };

export function createGeolocationStore(
  geolocation: GeolocationLike,
  options: PositionOptions = WATCH_OPTIONS,
): GeolocationStore {
  let state: GeolocationState = LOCATING;
  let watchId: number | null = null;
  let users = 0;
  const listeners = new Set<() => void>();

  function setState(next: GeolocationState) {
    state = next;
    for (const listener of listeners) listener();
  }

  function start() {
    watchId = geolocation.watchPosition(
      (pos) => setState(toReadyState(pos)),
      (err) => setState(toErrorState(err, state)),
      options,
    );
  }

  // 使う画面がなくなったら監視を止め、次に使い始めたときは最初の位置から待つ。
  function stop() {
    if (watchId !== null) {
      geolocation.clearWatch(watchId);
      watchId = null;
    }
    setState(LOCATING);
  }

  return {
    getSnapshot: () => state,
    subscribe(listener) {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
    acquire() {
      users += 1;
      if (users === 1) start();

      let released = false;
      return () => {
        if (released) return;
        released = true;
        users -= 1;
        if (users === 0) stop();
      };
    },
  };
}
