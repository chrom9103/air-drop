// クエリと履歴をつなぐ。開くときに履歴を積み、閉じるときは戻る（planClose）。
// ブラウザの history を引数で受けるので、node のテストで差し替えられる。

import { type Layer, type OpenChange, openInSearch, planClose } from "./query";

// history.state に入れるキー。
const STATE_KEY = "airdropOverlay";

// 下の履歴をいくつまで覚えておくか。重なる層は 3 つなので、普通はこれを超えない。
const MAX_PREVIOUS = 20;

type OverlayState = { previous: string[] };

export type HistoryLike = Pick<
  History,
  "state" | "pushState" | "replaceState" | "go"
>;

export type BrowserLike = {
  history: HistoryLike;
  location: Pick<Location, "pathname" | "search" | "hash">;
  // 戻ったあと（popstate）に一度だけ呼ぶ。
  onceAfterPop: (callback: () => void) => void;
};

function readPrevious(state: unknown): string[] {
  if (typeof state !== "object" || state === null) return [];
  const value = (state as Record<string, unknown>)[STATE_KEY];
  if (typeof value !== "object" || value === null) return [];
  const previous = (value as Partial<OverlayState>).previous;
  return Array.isArray(previous)
    ? previous.filter((s): s is string => typeof s === "string")
    : [];
}

// Next.js の値（__NA など）は入れない。入っていると Next.js は自分の呼び出しとみなし、
// useSearchParams との連動を飛ばす。Next.js の値は Next.js が pushState・replaceState の中で入れ直す。
function overlayState(previous: string[]) {
  return { [STATE_KEY]: { previous } satisfies OverlayState };
}

function urlWith(location: BrowserLike["location"], search: string) {
  return `${location.pathname}${search}${location.hash}`;
}

export function createOverlayNavigator(browser: BrowserLike) {
  const { history, location } = browser;

  function open(change: OpenChange) {
    const current = location.search;
    const next = openInSearch(current, change);
    if (next === current) return;
    const previous = [...readPrevious(history.state), current].slice(
      -MAX_PREVIOUS,
    );
    history.pushState(overlayState(previous), "", urlWith(location, next));
  }

  function close(layer: Layer) {
    const plan = planClose(location.search, readPrevious(history.state), layer);
    if (plan.kind === "none") return;
    if (plan.kind === "back") {
      history.go(-plan.steps);
      return;
    }

    const replace = () => {
      // いちばん古い履歴なので、下の履歴はない。
      history.replaceState(
        overlayState([]),
        "",
        urlWith(location, plan.search),
      );
    };
    if (plan.steps === 0) {
      replace();
    } else {
      browser.onceAfterPop(replace);
      history.go(-plan.steps);
    }
  }

  return { open, close };
}
