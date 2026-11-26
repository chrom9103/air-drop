"use client";

import { useEffect, useEffectEvent, useSyncExternalStore } from "react";
import { IN_RANGE_RELOAD_M } from "@/lib/drop/list-config";
import { deleteMyDrop, fetchMyDrops } from "@/lib/drop/mine";
import { createMyDropsStore, type MyDropsState } from "@/lib/drop/mine-store";
import type { GeoPosition } from "@/lib/geolocation/state";

// 401・403・見られなくなったときの呼び出し先。フックを使う部品が付くたびに、最新のものに差し替える。
const handlers = {
  onLoginRequired: () => {},
  onOnboardingRequired: () => {},
  onGone: (message: string) => {
    void message;
  },
};

// ページ全体で 1 つだけ持つ（lib/drop/mine-store.ts）。
const store = createMyDropsStore({
  fetchList: fetchMyDrops,
  deleteDrop: deleteMyDrop,
  now: () => Date.now(),
  onLoginRequired: () => handlers.onLoginRequired(),
  onOnboardingRequired: () => handlers.onOnboardingRequired(),
  onGone: (message) => handlers.onGone(message),
});

type Options = {
  // 一覧を開いているか。開いている間だけ読む。
  open: boolean;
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

export type MyDrops = {
  state: MyDropsState;
  // 「もう一度読み込む」。
  reload: () => void;
  remove: (id: string) => void;
  extend: (id: string, expiresAt: string) => void;
  drop: (id: string, message: string) => void;
};

// 自分の Drop の一覧（GET /v1/me/drops）を、いつ読むかを決めて読む（D1、FE-15）。
// 開いたとき・B4 から戻ったとき・つながったとき・画面が表に戻ったとき・10m 動いたとき（仮。IN_RANGE_RELOAD_M）に読む。
// B4 が重なっている間は読まない。
// オフラインのうちは読まない（前に読めた一覧を出す）。閉じたら読んでいる途中のものを中断する。
// 一覧は、フックを使う部品が外れるまで（ログインや A4 に移るまで）メモリに残す。
// 外れたら消す。消さないと、ログインに戻ったときに前の人の一覧（中身の見出し）がメモリに残るため。
export function useMyDrops({
  open,
  covered,
  position,
  online,
  onLoginRequired,
  onOnboardingRequired,
  onGone,
}: Options): MyDrops {
  useEffect(() => {
    handlers.onLoginRequired = onLoginRequired;
    handlers.onOnboardingRequired = onOnboardingRequired;
    handlers.onGone = onGone;
  }, [onLoginRequired, onOnboardingRequired, onGone]);

  useEffect(() => () => store.reset(), []);

  const state = useSyncExternalStore(
    store.subscribe,
    store.getSnapshot,
    store.getSnapshot,
  );

  // 一覧が見えているか。
  const active = open && !covered;

  // 読み込みは、その時点の位置で行う（位置が変わるたびに effect を動かさないため）。
  const loadNow = useEffectEvent(() => store.load(position));

  useEffect(() => {
    if (!active) return;
    if (online) loadNow();
    return () => store.stop();
  }, [active, online]);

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
  }, [active, online, position]);

  return {
    state,
    reload: () => store.load(position),
    remove: (id) => void store.remove(id),
    extend: store.extend,
    drop: store.drop,
  };
}
