// iOS の Safari で、入力欄に合わせて拡大されたページの倍率を 1 に戻す。
// Safari の「ぁあ」で表示倍率を 100% 未満にしていると、16px の入力欄でも自動で拡大される。
// 地図やプレビューは二本指の操作を受け取るので、利用者がピンチで縮めて戻すこともできない。
// viewport に一時的に maximum-scale=1 を足すと倍率が 1 に戻り、すぐ元に戻せばピンチでの拡大は残る。
// Safari の仕様にはない動きに頼っているので、効かない版があってもよいように、失敗しても何もしない。

// maximum-scale=1 を付けておく時間（ミリ秒）。短すぎると倍率が戻る前に外れるおそれがある。
export const RESET_ZOOM_HOLD_MS = 300;

type ZoomEnv = {
  doc: Pick<Document, "activeElement" | "querySelector">;
  // visualViewport.scale。取れなければ undefined。
  scale: number | undefined;
  schedule: (fn: () => void, ms: number) => unknown;
};

function browserEnv(): ZoomEnv {
  return {
    doc: document,
    scale: window.visualViewport?.scale,
    schedule: (fn, ms) => window.setTimeout(fn, ms),
  };
}

export function resetPageZoom(env: ZoomEnv = browserEnv()): void {
  // フォーカスが残っていると、Safari がまた入力欄へ拡大し直す。
  const active = env.doc.activeElement as { blur?: () => void } | null;
  active?.blur?.();

  // 拡大されていなければ、viewport には触れない。
  if (env.scale === undefined || env.scale <= 1) return;

  const meta = env.doc.querySelector('meta[name="viewport"]');
  if (!meta) return;
  const original = meta.getAttribute("content");
  if (original === null) return;

  meta.setAttribute("content", `${original}, maximum-scale=1`);
  env.schedule(
    () => meta.setAttribute("content", original),
    RESET_ZOOM_HOLD_MS,
  );
}
