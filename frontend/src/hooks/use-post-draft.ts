"use client";

import { useSyncExternalStore } from "react";
import { type Draft, EMPTY_DRAFT, postDraft } from "@/lib/post/draft";

function getServerSnapshot(): Draft {
  return EMPTY_DRAFT;
}

// 投稿の下書き（src/lib/post/draft.ts）を読む。書き換えは postDraft.update・postDraft.clear で行う。
export function usePostDraft(): Draft {
  return useSyncExternalStore(
    postDraft.subscribe,
    postDraft.getSnapshot,
    getServerSnapshot,
  );
}
