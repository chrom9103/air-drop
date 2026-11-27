// 一覧（D1 自分の Drop・D2 拾った Drop）の状態と、その移り変わり。D1 と D2 で別々に作る。
// 読み直し・削除（D1 だけ）・O2 が重なるので、React の外のストアにして useSyncExternalStore で読む（lib/drop/session.ts と同じ）。
// 通信の関数は引数で受けるので、node のテストで確かめられる。
// 中身の見出し・位置は個人情報なので、console に出さない（docs/logging-and-errors.md）。

import type { LatLng } from "@/lib/map/geo";
import {
  type DropListItem,
  extendItem,
  type FetchList,
  type ListPosition,
  listFailure,
  shouldReloadForPosition,
} from "./list";
import { type DeleteOutcome, deleteFailure } from "./mine";

type Position = ListPosition;

export type RowStatus =
  // 削除している途中。行を薄くし、操作を止める。
  | { kind: "deleting" }
  // 削除できなかった。行の下に文言を出す。
  | { kind: "failed"; message: string };

export type DropListState = {
  // 最後に読めた一覧。一度も読めていなければ null。
  items: DropListItem[] | null;
  // 最後に読めた時刻（端末の時計、ミリ秒）。
  loadedAt: number | null;
  loading: boolean;
  // 最後の読み込みに失敗したか（ログイン・A4 に移るときを除く）。
  failed: boolean;
  rows: ReadonlyMap<string, RowStatus>;
};

export type DropListDeps = {
  fetchList: FetchList;
  // 削除（D1 だけ）。渡さなければ remove は何もしない。
  deleteDrop?: (id: string) => Promise<DeleteOutcome>;
  now: () => number;
  onLoginRequired: () => void;
  onOnboardingRequired: () => void;
  // 見られなくなった Drop の行を消した。message を知らせに出す（「このDropは空気に溶けました」）。
  onGone: (message: string) => void;
};

export type DropListStore = {
  getSnapshot: () => DropListState;
  subscribe: (listener: () => void) => () => void;
  // 読み込む（開いたとき・つながったとき・表に戻ったとき・「もう一度読み込む」）。読んでいる途中なら、前を中断する。
  load: (position: Position | null) => void;
  // 前に読もうとした位置から thresholdM 以上動いた（または位置が分かった）ら読み直す。読んでいる途中なら何もしない。
  reloadIfMoved: (position: Position | null, thresholdM: number) => void;
  // 削除する（確かめた後。D1 だけ）。
  remove: (id: string) => Promise<void>;
  // O2 を送れて寿命が延びた。
  extend: (id: string, expiresAt: string) => void;
  // 見られなくなった（O2 で 404）。行を消して知らせる。
  drop: (id: string, message: string) => void;
  // 閉じた。読んでいる途中なら中断する。一覧は残す（開き直したとき・オフラインのときに出す）。
  stop: () => void;
  // ログインや A4 に移った。通信を中断して、一覧を消す。
  reset: () => void;
};

const INITIAL: DropListState = {
  items: null,
  loadedAt: null,
  loading: false,
  failed: false,
  rows: new Map(),
};

export function createDropListStore(deps: DropListDeps): DropListStore {
  let state: DropListState = INITIAL;
  let controller: AbortController | null = null;
  // 最後に読もうとした位置。位置なしで読んだら null。まだ読んでいなければ undefined。
  // 読めた位置ではなく読もうとした位置と比べる（失敗が続いたときに、読み直しを繰り返さないため）。
  let attemptedAt: LatLng | null | undefined;
  // reset のたびに増やす。削除の途中で消されたら、その結果を当てない。
  let generation = 0;
  const listeners = new Set<() => void>();

  function set(patch: Partial<DropListState>) {
    state = { ...state, ...patch };
    for (const listener of listeners) listener();
  }

  function setRow(id: string, status: RowStatus | null) {
    const rows = new Map(state.rows);
    if (status) rows.set(id, status);
    else rows.delete(id);
    set({ rows });
  }

  function without(id: string): DropListItem[] | null {
    return state.items?.filter((item) => item.id !== id) ?? null;
  }

  function load(position: Position | null) {
    controller?.abort();
    const current = new AbortController();
    controller = current;
    attemptedAt = position ? { lat: position.lat, lng: position.lng } : null;
    set({ loading: true });
    void deps.fetchList(position, current.signal).then((outcome) => {
      if (current.signal.aborted) return;
      controller = null;
      if (outcome.ok) {
        set({
          items: outcome.items,
          loadedAt: deps.now(),
          loading: false,
          failed: false,
        });
        return;
      }
      const failure = listFailure(outcome.code);
      if (failure.kind === "login") {
        set({ loading: false });
        deps.onLoginRequired();
        return;
      }
      if (failure.kind === "onboarding") {
        set({ loading: false });
        deps.onOnboardingRequired();
        return;
      }
      set({ loading: false, failed: true });
    });
  }

  return {
    getSnapshot: () => state,
    subscribe(listener) {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    load,
    reloadIfMoved(position, thresholdM) {
      if (state.loading || attemptedAt === undefined) return;
      if (shouldReloadForPosition(attemptedAt, position, thresholdM)) {
        load(position);
      }
    },
    async remove(id) {
      const deleteDrop = deps.deleteDrop;
      if (!deleteDrop) return;
      // 一覧にない行（もう消した・寿命が尽きた）は送らない。削除している途中も送らない。
      if (!state.items?.some((item) => item.id === id)) return;
      if (state.rows.get(id)?.kind === "deleting") return;
      setRow(id, { kind: "deleting" });
      const started = generation;
      const outcome = await deleteDrop(id);
      if (started !== generation) return;
      if (outcome.ok) {
        const rows = new Map(state.rows);
        rows.delete(id);
        set({ items: without(id), rows });
        return;
      }
      const failure = deleteFailure(outcome.code);
      switch (failure.kind) {
        case "login":
          setRow(id, null);
          deps.onLoginRequired();
          return;
        case "onboarding":
          setRow(id, null);
          deps.onOnboardingRequired();
          return;
        case "gone": {
          const rows = new Map(state.rows);
          rows.delete(id);
          set({ items: without(id), rows });
          deps.onGone(failure.message);
          return;
        }
        case "retry":
          setRow(id, { kind: "failed", message: failure.message });
          return;
      }
    },
    extend(id, expiresAt) {
      if (state.items) set({ items: extendItem(state.items, id, expiresAt) });
    },
    drop(id, message) {
      if (!state.items?.some((item) => item.id === id)) return;
      set({ items: without(id) });
      deps.onGone(message);
    },
    stop() {
      controller?.abort();
      controller = null;
      if (state.loading) set({ loading: false });
    },
    reset() {
      generation += 1;
      controller?.abort();
      controller = null;
      attemptedAt = undefined;
      if (state !== INITIAL) {
        state = INITIAL;
        for (const listener of listeners) listener();
      }
    },
  };
}
