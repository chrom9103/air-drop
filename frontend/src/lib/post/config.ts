// 投稿（C1）の設定値（FE-11）。要件定義書に値がないものは仮の値で、PR に仮であることを書く。

// 置く前にフロントで確かめる、位置の誤差の上限（m。仮の値）。
// backend の LOCATION_MAX_ACCURACY_M の既定値（50）と同じにしている。最終的な判定はサーバーが行う。
// 値を二重に持つので、backend の既定値を変えるときは、ここも合わせる。
export const PLACE_MAX_ACCURACY_M = 50;
