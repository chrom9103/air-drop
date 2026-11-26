// 現在地の印の HTML（visual-design.md 3.2）。MapLibre の Marker に渡す。
// Marker は地図のレイヤーより上に出るので、光の粒（FE-07）より必ず上になる。
// - 向きが分かるとき：カーナビ風の矢印（#0E7490、幅 18px・高さ 22px、白・3px の縁取り）。
// - 一度も向きが分かっていないとき：円（直径 16px、白・3px の縁取り）。
// 縁取りは paint-order: stroke で塗りの下に描くので、線の太さは見える幅の 2 倍（6）にする。
// 現在地を更新できず直前の位置を出しているときは、灰色 #5A6478 にする（FE-18。デザインキャンバス「E 現在地を更新できない」）。

const PRIMARY = "#0e7490";
const STALE = "#5a6478";

function arrowSvg(color: string) {
  return `<svg width="24" height="28" viewBox="-3 -3 24 28" aria-hidden="true">
  <path d="M9 0 L18 22 L9 17 L0 22 Z" fill="${color}" stroke="#ffffff" stroke-width="6" stroke-linejoin="round" paint-order="stroke" />
</svg>`;
}

function dotSvg(color: string) {
  return `<svg width="22" height="22" viewBox="0 0 22 22" aria-hidden="true">
  <circle cx="11" cy="11" r="8" fill="${color}" stroke="#ffffff" stroke-width="6" paint-order="stroke" />
</svg>`;
}

export type LocationMarkerElement = {
  element: HTMLElement;
  // 矢印か円か、灰色（直前の位置）かを切り替える。
  show: (arrow: boolean, stale: boolean) => void;
};

export function createLocationMarkerElement(): LocationMarkerElement {
  const element = document.createElement("div");
  element.setAttribute("role", "img");
  element.setAttribute("aria-label", "現在地");
  element.style.pointerEvents = "none";

  let shown: string | null = null;
  return {
    element,
    show(arrow, stale) {
      const color = stale ? STALE : PRIMARY;
      const key = `${arrow}:${color}`;
      if (key === shown) return;
      shown = key;
      element.innerHTML = arrow ? arrowSvg(color) : dotSvg(color);
      element.setAttribute(
        "aria-label",
        stale ? "現在地（更新できていない直前の位置）" : "現在地",
      );
    },
  };
}
