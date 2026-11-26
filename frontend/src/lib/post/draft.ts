// 投稿（C1）の下書き。ページを開いている間だけメモリに持つ（FE-11）。
// シートを閉じても、A4 に移って地図が外れても残り、投稿に成功したら消す。リロードすると消える。
// Drop の中身は個人情報なので、localStorage・sessionStorage・console には出さない（docs/logging-and-errors.md）。
// ログインに戻すとき（401）も消す。同じ端末で別の人がログインしたときに、前の人の下書きを見せないため。
// 写真（FE-12）は縮めたもの、音声（FE-13）は録音したものを持ち、外したり差し替えたり消したりしたら、
// 表示・再生用の object URL を解放する。
// 写真は縮め終わってから、音声は録音を止めてから入れる（非同期）ので、その間に消されたら結果は入れない（updateSince）。
// React に依存しないので、node のテストで確かめる。フックは src/hooks/use-post-draft.ts。

import type { DraftAudio } from "./audio";
import type { DraftImage } from "./image";
import type { DraftText } from "./validate";

export type Draft = DraftText & {
  image: DraftImage | null;
  audio: DraftAudio | null;
};

// 非同期に作ってから入れるもの（写真・音声）。
export type DraftMedia = Partial<Pick<Draft, "image" | "audio">>;

export const EMPTY_DRAFT: Draft = {
  bodyText: "",
  handleName: "",
  image: null,
  audio: null,
};

export type DraftStore = {
  getSnapshot: () => Draft;
  subscribe: (listener: () => void) => () => void;
  update: (change: Partial<Draft>) => void;
  clear: () => void;
  // clear した回数。非同期の処理が、始めてから下書きが消されたかを確かめるのに使う。
  getGeneration: () => number;
  // generation のときから clear されていなければ、写真・音声を入れて true を返す。
  // clear されていたら入れずに、その object URL を解放して false を返す。
  updateSince: (generation: number, media: DraftMedia) => boolean;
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
      next.image === draft.image &&
      next.audio === draft.audio
    ) {
      return;
    }
    if (draft.image && draft.image !== next.image) {
      URL.revokeObjectURL(draft.image.url);
    }
    if (draft.audio && draft.audio !== next.audio) {
      URL.revokeObjectURL(draft.audio.url);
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
    // 下書きが空のままでも回数を進めて知らせる（縮めている途中の写真・録音中の音声や、欄の表示を捨てさせるため）。
    clear: () => {
      generation++;
      if (draft === EMPTY_DRAFT) {
        notify();
        return;
      }
      set(EMPTY_DRAFT);
    },
    getGeneration: () => generation,
    updateSince: (since, media) => {
      if (since !== generation) {
        if (media.image) URL.revokeObjectURL(media.image.url);
        if (media.audio) URL.revokeObjectURL(media.audio.url);
        return false;
      }
      set({ ...draft, ...media });
      return true;
    },
  };
}

// ページ全体で 1 つだけ持つ。
export const postDraft = createDraftStore();
