"use client";

import { useEffect, useEffectEvent, useSyncExternalStore } from "react";
import { IN_RANGE_RELOAD_M } from "@/lib/drop/list-config";
import {
  createDropListStore,
  type DropListDeps,
  type DropListState,
  type DropListStore,
} from "@/lib/drop/list-store";
import { deleteMyDrop, fetchMyDrops } from "@/lib/drop/mine";
import { fetchMyCatches } from "@/lib/drop/picked";
import type { GeoPosition } from "@/lib/geolocation/state";

type Handlers = {
  onLoginRequired: () => void;
  onOnboardingRequired: () => void;
  onGone: (message: string) => void;
};

// 一覧のストアと、401・403・見られなくなったときの呼び出し先を差し替える関数の組。
// 呼び出し先は、フックを使う部品が付くたびに、最新のものに差し替える。
export type DropListSource = {
  store: DropListStore;
  setHandlers: (next: Handlers) => void;
};

function createSource(
  deps: Pick<DropListDeps, "fetchList" | "deleteDrop">,
): DropListSource {
  let handlers: Handlers = {
    onLoginRequired: () => {},
    onOnboardingRequired: () => {},
    onGone: () => {},
  };
  const store = createDropListStore({
    ...deps,
    now: () => Date.now(),
    onLoginRequired: () => handlers.onLoginRequired(),
    onOnboardingRequired: () => handlers.onOnboardingRequired(),
    onGone: (message) => handlers.onGone(message),
  });
  return {
    store,
    setHandlers: (next) => {
      handlers = next;
    },
  };
}

// それぞれページ全体で 1 つだけ持つ（lib/drop/list-store.ts）。
// 自分の Drop（D1）：GET /v1/me/drops、削除は DELETE /v1/drops/{id}。
export const myDropsSource = createSource({
  fetchList: fetchMyDrops,
  deleteDrop: deleteMyDrop,
});
// 拾った Drop（D2）：GET /v1/me/catches。削除はない。
export const pickedDropsSource = createSource({ fetchList: fetchMyCatches });

type Options = {
  // 一覧の上に B4（?drop=<id>）が重なっているか。閉じて一覧に戻ったときに読み直す
  // （B4 で O2 を送って寿命が延びた・404 で見られなくなったことを、一覧に映すため）。
  covered: boolean;
  // 地図に出している位置。25m 以内か（in_range）の判定に渡す。なければ null。
  position: GeoPosition | null;
  online: boolean;
  onLoginRequired: () => void;
  onOnboardingRequired: () => void;
  // 見られなくなった Drop の行を消した。message を知らせる。
  onGone: (message: string) => void;
};

export type DropList = {
  state: DropListState;
  // 「もう一度読み込む」。
  reload: () => void;
  // 削除する（D1 だけ。D2 のストアでは何もしない）。
  remove: (id: string) => void;
  extend: (id: string, expiresAt: string) => void;
  drop: (id: string, message: string) => void;
};

// 一覧（D1・D2）を、いつ読むかを決めて読む。一覧の中身の部品（開いているタブ）で使う。
// 開いたとき（部品が付いたとき）・B4 から戻ったとき・つながったとき・画面が表に戻ったとき・10m 動いたとき（仮。IN_RANGE_RELOAD_M）に読む。
// B4 が重なっている間は読まない。
// オフラインのうちは読まない（前に読めた一覧を出す）。閉じたら読んでいる途中のものを中断する。
// 一覧は閉じてもタブを切り替えても残す（開き直したとき・オフラインのときに出す）。消すのは useClearDropListsOnLeave。
export function useDropList(
  { store, setHandlers }: DropListSource,
  {
    covered,
    position,
    online,
    onLoginRequired,
    onOnboardingRequired,
    onGone,
  }: Options,
): DropList {
  useEffect(() => {
    setHandlers({ onLoginRequired, onOnboardingRequired, onGone });
  }, [setHandlers, onLoginRequired, onOnboardingRequired, onGone]);

  const state = useSyncExternalStore(
    store.subscribe,
    store.getSnapshot,
    store.getSnapshot,
  );

  // 一覧が見えているか。
  const active = !covered;

  // 読み込みは、その時点の位置で行う（位置が変わるたびに effect を動かさないため）。
  const loadNow = useEffectEvent(() => store.load(position));

  useEffect(() => {
    if (!active) return;
    if (online) loadNow();
    return () => store.stop();
  }, [active, online, store]);

  // 画面が表に戻ったら読み直す（寿命・in_range が変わっているかもしれないため）。
  useEffect(() => {
    if (!active) return;
    function onVisibilityChange() {
      if (document.visibilityState === "visible" && navigator.onLine) {
        loadNow();
      }
    }
    document.addEventListener("visibilitychange", onVisibilityChange);
    return () =>
      document.removeEventListener("visibilitychange", onVisibilityChange);
  }, [active]);

  // 歩いて近づいたときに O2 のボタンを出すため、動いたら読み直す。
  useEffect(() => {
    if (active && online) store.reloadIfMoved(position, IN_RANGE_RELOAD_M);
  }, [active, online, position, store]);

  return {
    state,
    reload: () => store.load(position),
    remove: (id) => void store.remove(id),
    extend: store.extend,
    drop: store.drop,
  };
}

// 部品が外れたら（ログインや A4 に移ったとき）、D1・D2 の一覧を消す。地図の上に常に付いている部品で使う。
// 消さないと、ログインに戻ったときに前の人の一覧（中身の見出し）がメモリに残るため。
export function useClearDropListsOnLeave(): void {
  useEffect(
    () => () => {
      myDropsSource.store.reset();
      pickedDropsSource.store.reset();
    },
    [],
  );
}
