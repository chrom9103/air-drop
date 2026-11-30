// 管理画面（F1、FE-20）の設定値。デザインキャンバスに値がないものは仮の値。

// この幅から、表と右の詳細パネル（FA）にする。それより狭ければ一覧 → 詳細の 2 画面（FAm1〜3）。
// デザインキャンバス「F1 は案A に決定」の「PC（960px 以上）」。CSS の min-[960px] と合わせる。
export const ADMIN_WIDE_MIN_WIDTH_PX = 960;

// 一覧を下に引っぱって読み直すときの、読み直すまでの距離（px。仮の値）。
export const PULL_REFRESH_THRESHOLD_PX = 64;

// 引っぱった距離に対して、一覧を下げる割合（指より遅く動かして、引っぱっている感じを出す。仮の値）。
export const PULL_REFRESH_RESISTANCE = 0.5;

// 一覧を下げる最大の距離（px。仮の値）。
export const PULL_REFRESH_MAX_PX = 96;

// 操作のあとの知らせを出しておく時間（ミリ秒。仮の値。D1・D2 の知らせと同じ 3 秒）。
export const ADMIN_NOTICE_MS = 3000;
