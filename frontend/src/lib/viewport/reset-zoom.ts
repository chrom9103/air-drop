// iOS の Safari で、入力欄に合わせて拡大されたページの倍率を 1 に戻す。
// Safari の「ぁあ」で表示倍率を 100% 未満にしていると、16px の入力欄でも自動で拡大される。
// 地図やプレビューは二本指の操作を受け取るので、利用者がピンチで縮めて戻すこともできない。
// viewport に一時的に maximum-scale=1 を足すと倍率が 1 に戻り、すぐ元に戻せばピンチでの拡大は残る。
// Safari の仕様にはない動きに頼っているので、効かない版があってもよいように、失敗しても何もしない。

// maximum-scale=1 を付けておく時間（ミリ秒）。仮の値。短すぎると倍率が戻る前に外れるおそれがある。
export const RESET_ZOOM_HOLD_MS = 300;

export type ZoomEnv = {
  doc: Pick<Document, "activeElement" | "querySelector">;
  // 呼ばれた時点の visualViewport.scale。取れなければ undefined。
  getScale: () => number | undefined;
  schedule: (fn: () => void, ms: number) => unknown;
  cancel: (timer: unknown) => void;
};

// 元に戻す前にまた呼ばれても、最初に覚えた content に戻せるよう、待っている間の状態を持つ。
export function createZoomReset(env: ZoomEnv): () => void {
  let pending: { meta: Element; original: string; timer: unknown } | null =
    null;

  function restore() {
    if (!pending) return;
    pending.meta.setAttribute("content", pending.original);
    pending = null;
  }

  return () => {
    // フォーカスが残っていると、Safari がまた入力欄へ拡大し直す。
    const active = env.doc.activeElement as { blur?: () => void } | null;
    active?.blur?.();

    // 拡大されていなければ、viewport には触れない（待っている復元はそのまま走る）。
    const scale = env.getScale();
    if (scale === undefined || scale <= 1) return;

    if (pending) {
      // すでに足してある。元の content は変えず、戻すのを延ばすだけにする。
      env.cancel(pending.timer);
      pending.timer = env.schedule(restore, RESET_ZOOM_HOLD_MS);
      return;
    }

    const meta = env.doc.querySelector('meta[name="viewport"]');
    if (!meta) return;
    const original = meta.getAttribute("content");
    if (original === null) return;

    meta.setAttribute("content", `${original}, maximum-scale=1`);
    pending = {
      meta,
      original,
      timer: env.schedule(restore, RESET_ZOOM_HOLD_MS),
    };
  };
}

let browserReset: (() => void) | null = null;

export function resetPageZoom(): void {
  browserReset ??= createZoomReset({
    doc: document,
    getScale: () => window.visualViewport?.scale,
    schedule: (fn, ms) => window.setTimeout(fn, ms),
    cancel: (timer) => window.clearTimeout(timer as number),
  });
  browserReset();
}
