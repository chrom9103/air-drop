// 現在地の印の HTML（visual-design.md 3.2）。MapLibre の Marker に渡す。
// Marker は地図のレイヤーより上に出るので、光の粒（FE-07）より必ず上になる。
// - 向きが分かるとき：カーナビ風の矢印（#0E7490、幅 18px・高さ 22px、白・3px の縁取り）。
// - 一度も向きが分かっていないとき：円（直径 16px、白・3px の縁取り）。
// 縁取りは paint-order: stroke で塗りの下に描くので、線の太さは見える幅の 2 倍（6）にする。

const ARROW_SVG = `<svg width="24" height="28" viewBox="-3 -3 24 28" aria-hidden="true">
  <path d="M9 0 L18 22 L9 17 L0 22 Z" fill="#0e7490" stroke="#ffffff" stroke-width="6" stroke-linejoin="round" paint-order="stroke" />
</svg>`;

const DOT_SVG = `<svg width="22" height="22" viewBox="0 0 22 22" aria-hidden="true">
  <circle cx="11" cy="11" r="8" fill="#0e7490" stroke="#ffffff" stroke-width="6" paint-order="stroke" />
</svg>`;

export type LocationMarkerElement = {
  element: HTMLElement;
  // 矢印か円かを切り替える。
  showArrow: (arrow: boolean) => void;
};

export function createLocationMarkerElement(): LocationMarkerElement {
  const element = document.createElement("div");
  element.setAttribute("role", "img");
  element.setAttribute("aria-label", "現在地");
  element.style.pointerEvents = "none";

  let arrow: boolean | null = null;
  return {
    element,
    showArrow(next) {
      if (next === arrow) return;
      arrow = next;
      element.innerHTML = next ? ARROW_SVG : DOT_SVG;
    },
  };
}
