// 投稿（C1）の下書き。ページを開いている間だけメモリに持つ（FE-11）。
// シートを閉じても、A4 に移って地図が外れても残り、投稿に成功したら消す。リロードすると消える。
// Drop の中身は個人情報なので、localStorage・sessionStorage・console には出さない（docs/logging-and-errors.md）。
// ログインに戻すとき（401）も消す。同じ端末で別の人がログインしたときに、前の人の下書きを見せないため。
// 写真（FE-12）は縮めたものを持ち、外したり差し替えたり消したりしたら、表示用の object URL を解放する。
// React に依存しないので、node のテストで確かめる。フックは src/hooks/use-post-draft.ts。

import type { DraftImage } from "./image";
import type { DraftText } from "./validate";

export type Draft = DraftText & { image: DraftImage | null };

export const EMPTY_DRAFT: Draft = { bodyText: "", handleName: "", image: null };

export type DraftStore = {
  getSnapshot: () => Draft;
  subscribe: (listener: () => void) => () => void;
  update: (change: Partial<Draft>) => void;
  clear: () => void;
};

// useSyncExternalStore で使えるよう、変わらないあいだは同じオブジェクトを返す。
export function createDraftStore(): DraftStore {
  let draft = EMPTY_DRAFT;
  const listeners = new Set<() => void>();

  function set(next: Draft) {
    if (
      next.bodyText === draft.bodyText &&
      next.handleName === draft.handleName &&
      next.image === draft.image
    ) {
      return;
    }
    if (draft.image && draft.image !== next.image) {
      URL.revokeObjectURL(draft.image.url);
    }
    draft = next;
    for (const listener of listeners) listener();
  }

  return {
    getSnapshot: () => draft,
    subscribe: (listener) => {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    update: (change) => set({ ...draft, ...change }),
    clear: () => set(EMPTY_DRAFT),
  };
}

// ページ全体で 1 つだけ持つ。
export const postDraft = createDraftStore();
