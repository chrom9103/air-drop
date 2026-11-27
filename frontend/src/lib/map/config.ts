// 地図（B1）の設定値（FE-06）。要件定義書に値がないものは仮の値で、PR に仮であることを書く。

// スタイル（scripts/generate-map-style.mts で作る。public/map/style.json）。
export const MAP_STYLE_URL = "/map/style.json";

// キャンパスの境界を読めないとき（読む前を含む）に使う、仮の中心（青山学院大学 相模原キャンパスのあたり）。
export const FALLBACK_CENTER: [lng: number, lat: number] = [139.4025, 35.5667];

// 仮の中心を使うときの拡大率（仮の値）。キャンパス全体が入る程度。
export const FALLBACK_ZOOM = 16;

// キャンパスの境界に合わせて表示するときの、画面の端との余白（px）。
export const CAMPUS_FIT_PADDING_PX = 24;

// 地図を動かせる範囲。キャンパスの境界を囲む四角形を、まわりにこの距離（m）だけ広げる（仮の値）。
export const MAX_BOUNDS_MARGIN_M = 1000;

// キャンパスの外側に重ねる幕（visual-design.md 1 章：白 #FFFFFF・不透明度 70%）。
export const OUTSIDE_MASK_COLOR = "#ffffff";
export const OUTSIDE_MASK_OPACITY = 0.7;

// 拾える範囲の目安として現在地のまわりに描く円の半径（m）。requirements.md の「現在地から半径25m以内」。
export const RANGE_RADIUS_M = 25;

// 現在地に移るときの拡大率（仮の値）。25m の円が画面に十分大きく入る程度。
export const LOCATE_ZOOM = 18;

// 光の粒の段階を計算し直し、期限を過ぎた粒を消す間隔（ミリ秒。仮の値）。
// 粒ごとにタイマーを持つより単純で、30 秒の遅れなら利用者には分からない（推定）。
export const MARKER_TICK_MS = 30_000;

// 上部の導線（components/map/map-menu.tsx）を出す、画面の上端からの位置（px）。
// ノッチのある端末では、安全領域より下に出す。
export const MAP_MENU_TOP_PX = 16;

// 地図の状態の帯・白い札（FE-18）を出す、画面の上端からの位置（px）。
// 上部の導線（高さ 44px）の下に 12px あけて出す（デザインキャンバス「FE-18 状態の一覧」）。
// ノッチのある端末では、導線と同じだけ下げる（map-status-view.tsx）。
export const MAP_STATUS_TOP_PX = 72;

// D2 の「地図で見る」で粒へ移るときの、いちばん小さい拡大率（仮の値。現在地へ移るときと同じ）。
// いまの拡大率のほうが大きければ、そのままにする。
export const VIEW_ON_MAP_MIN_ZOOM = LOCATE_ZOOM;

// D2 の「地図で見る」で、粒を置く高さ（画面の上端から、画面の高さに対する割合。仮の値）。
// 上部の導線と、下から開く B4 のシートの間に入るようにする。
export const VIEW_ON_MAP_TOP_RATIO = 0.25;
