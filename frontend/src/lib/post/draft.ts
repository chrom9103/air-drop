// 投稿（C1）の下書き。ページを開いている間だけメモリに持つ（FE-11）。
// シートを閉じても、A4 に移って地図が外れても残り、投稿に成功したら消す。リロードすると消える。
// Drop の中身は個人情報なので、localStorage・sessionStorage・console には出さない（docs/logging-and-errors.md）。
// ログインに戻すとき（401）も消す。同じ端末で別の人がログインしたときに、前の人の下書きを見せないため。
// 写真（FE-12）は縮めたものを持ち、外したり差し替えたり消したりしたら、表示用の object URL を解放する。
// 写真は縮め終わってから入れる（非同期）ので、縮めている間に消されたら、その結果は入れない（updateImageSince）。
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
  // clear した回数。非同期の処理が、始めてから下書きが消されたかを確かめるのに使う。
  getGeneration: () => number;
  // generation のときから clear されていなければ、写真を入れて true を返す。
  // clear されていたら入れずに、写真の object URL を解放して false を返す。
  updateImageSince: (generation: number, image: DraftImage | null) => boolean;
};

// useSyncExternalStore で使えるよう、変わらないあいだは同じオブジェクトを返す。
export function createDraftStore(): DraftStore {
  let draft = EMPTY_DRAFT;
  let generation = 0;
  const listeners = new Set<() => void>();

  function notify() {
    for (const listener of listeners) listener();
  }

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
    notify();
  }

  return {
    getSnapshot: () => draft,
    subscribe: (listener) => {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    update: (change) => set({ ...draft, ...change }),
    // 下書きが空のままでも回数を進めて知らせる（縮めている途中の写真や、写真の欄の表示を捨てさせるため）。
    clear: () => {
      generation++;
      if (draft === EMPTY_DRAFT) {
        notify();
        return;
      }
      set(EMPTY_DRAFT);
    },
    getGeneration: () => generation,
    updateImageSince: (since, image) => {
      if (since !== generation) {
        if (image) URL.revokeObjectURL(image.url);
        return false;
      }
      set({ ...draft, image });
      return true;
    },
  };
}

// ページ全体で 1 つだけ持つ。
export const postDraft = createDraftStore();
