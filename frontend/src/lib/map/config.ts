// 地図（B1）の設定値（FE-06）。要件定義書に値がないものは仮の値で、PR に仮であることを書く。

// スタイル（scripts/generate-map-style.mts で作る。public/map/style.json）。
export const MAP_STYLE_URL = "/map/style.json";

// キャンパスの境界を読む前に使う、仮の中心（青山学院大学 相模原キャンパスのあたり）。
// 境界を読めるようになったら（FE-06 の 2 つ目の PR）、境界に合わせて表示する。
export const FALLBACK_CENTER: [lng: number, lat: number] = [139.4025, 35.5667];

// 仮の中心を使うときの拡大率（仮の値）。キャンパス全体が入る程度。
export const FALLBACK_ZOOM = 16;
