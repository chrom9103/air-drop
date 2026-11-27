// クエリと履歴をつなぐ。開くときに履歴を積み、閉じるときは戻る（planClose）。
// ブラウザの history を引数で受けるので、node のテストで差し替えられる。

import {
  closeInSearch,
  hasLayerOrAbove,
  isDropId,
  type Layer,
  type OpenChange,
  openInSearch,
  parseOverlay,
  planClose,
  sameOverlay,
} from "./query";

// history.state に入れるキー。
const STATE_KEY = "airdropOverlay";

// 戻る（history.go）のあと、popstate をどこまで待つか。
// 戻れなかったとき（ブラウザが古い履歴を捨てていたときなど）に、開閉を受け付けないままにしないため。
export const POP_TIMEOUT_MS = 1000;

type OverlayState = { previous: string[] };

export type HistoryLike = Pick<
  History,
  "state" | "pushState" | "replaceState" | "go"
>;

export type BrowserLike = {
  history: HistoryLike;
  location: Pick<Location, "pathname" | "search" | "hash">;
  // popstate のたびに呼ぶ。戻り値の関数で解除する。
  onPop: (callback: () => void) => () => void;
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

  // 戻っている途中か。history.go は popstate が来るまで終わらないので、その間の開閉は受け付けない。
  // 受け付けると、古いクエリをもとにもう一度戻り、アプリの外に出てしまう。
  let traversing = false;

  // steps だけ戻る。戻り終えたら（popstate のあと）afterPop を呼ぶ。
  function back(steps: number, afterPop?: () => void) {
    traversing = true;
    const finish = () => {
      traversing = false;
      unsubscribe();
      clearTimeout(timer);
    };
    const unsubscribe = browser.onPop(() => {
      finish();
      afterPop?.();
    });
    // popstate が来ないときは、待つのをやめる。afterPop も呼ばない。
    const timer = setTimeout(finish, POP_TIMEOUT_MS);
    history.go(-steps);
  }

  function open(change: OpenChange) {
    if (traversing) return;
    // 形の合わない ID は parseOverlay が無視するので、積むと閉じられない履歴になる。
    if (change.layer === "drop" && !isDropId(change.value)) return;
    const current = location.search;
    const next = openInSearch(current, change);
    if (sameOverlay(next, current)) return;
    const previous = [...readPrevious(history.state), current];
    history.pushState(overlayState(previous), "", urlWith(location, next));
  }

  // その層（と、それより上）を閉じる。閉じ終えたら（戻り終えたら）then を呼ぶ。
  // 戻れなかったとき（popstate が来なかったとき）は then も呼ばない。
  function close(layer: Layer, then?: () => void) {
    if (traversing) return;
    const plan = planClose(location.search, readPrevious(history.state), layer);
    if (plan.kind === "none") {
      then?.();
      return;
    }
    if (plan.kind === "back") {
      back(plan.steps, then);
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
      then?.();
    } else {
      back(plan.steps, () => {
        // 利用者が自分で戻ったなどで、いちばん古い履歴に着いていなければ書き換えない。
        if (readPrevious(history.state).length === 0) replace();
        then?.();
      });
    }
  }

  // layer を閉じてから change を開く。D2 の「地図で見る」で、一覧を閉じて B4 を開くのに使う
  // （戻るボタンで一覧ではなく地図に戻るように）。閉じている途中は開けないので、戻り終えてから開く。
  function closeThenOpen(layer: Layer, change: OpenChange) {
    close(layer, () => open(change));
  }

  // 1 つ前の画面（change を開いた画面）に戻る。C1 のプレビューから入力に戻る「直す」などに使う。
  // すぐ下の履歴がその画面なら、戻るボタンと同じく 1 つ戻る（履歴を増やさない）。
  // そうでなければ（リロードや URL を直接開いたときなど）、戻らずにいまの履歴をその画面に置き換える。
  function returnTo(change: OpenChange) {
    if (traversing) return;
    const current = location.search;
    const target = openInSearch(current, change);
    if (sameOverlay(target, current)) return;
    const previous = readPrevious(history.state);
    const below = previous.at(-1);
    if (below !== undefined && sameOverlay(below, target)) {
      back(1);
      return;
    }
    history.replaceState(overlayState(previous), "", urlWith(location, target));
  }

  // 戻らずに、いまの履歴からその層（と、それより上）を取り除く。下の履歴の記録はそのまま残す。
  // リロードや URL を直接開いたときに、モーダルを開き直さないために使う。
  // 戻ると、進むボタンでモーダルがまた開いてしまう。
  function dismissInPlace(layer: Layer) {
    if (traversing) return;
    const current = location.search;
    if (!hasLayerOrAbove(parseOverlay(current), layer)) return;
    history.replaceState(
      overlayState(readPrevious(history.state)),
      "",
      urlWith(location, closeInSearch(current, layer)),
    );
  }

  return { open, close, closeThenOpen, returnTo, dismissInPlace };
}

export type OverlayNavigator = ReturnType<typeof createOverlayNavigator>;
