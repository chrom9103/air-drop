// 投稿（C1）の設定値（FE-11）。要件定義書に値がないものは仮の値で、PR に仮であることを書く。

// 「長押しで落とす」の長さ（ミリ秒。仮の値）。動きを減らす設定のときも変えない。
export const LONG_PRESS_MS = 800;

// プレビュー（P2）で、現在地（落ちる場所）を置く画面の高さの位置（上端 0、下端 1。仮の値）。
// デザインキャンバス「C1 プレビュー」の矢印の位置（844px の画面で y≈550）に合わせた。
export const PREVIEW_ANCHOR_Y = 0.65;

// 投稿に成功したときの知らせを出しておく時間（ミリ秒。仮の値）。
export const PLACED_NOTICE_MS = 4000;

// 落とす演出（C2、FE-14）の時間など。値はすべて仮の値で、デザインキャンバス「C2 演出の段階とタイミング」の案。
// 実機で見て調整する前提。

// カードがしずくに縮む（ミリ秒）。
export const DROP_MORPH_MS = 300;
// しずくが待つ高さまで落ちる（ミリ秒）。
export const DROP_FALL_MS = 450;
// 待つ高さから矢印まで落ちて着地する（ミリ秒）。
export const DROP_LAND_MS = 220;
// 着地したしずくが横につぶれて消える（ミリ秒）。
export const DROP_SPLASH_MS = 150;
// 波紋が広がって消える（ミリ秒）。
export const DROP_RIPPLE_MS = 700;
// 失敗したときに、しずくからカードに戻る（ミリ秒）。
export const DROP_BACK_MS = 400;
// 動きを減らす設定のときに、カードを消す・戻す（ミリ秒）。
export const DROP_REDUCED_FADE_MS = 300;
// しずくが応答を待つ高さ（矢印の何 px 上か）。
export const DROP_HOVER_OFFSET_PX = 80;
// 応答を待つ間の揺れの幅（上下それぞれ px）と周期（ミリ秒）。
export const DROP_BOB_PX = 4;
export const DROP_BOB_PERIOD_MS = 1200;
// 応答を待ち始めてから「置いています…」を出すまで（ミリ秒）。
export const DROP_WAIT_NOTICE_MS = 1500;
// 置けたあと、Realtime で自分の粒が届くのを待つ長さ（ミリ秒）。来なければ波紋だけで終える。
export const MARKER_ARRIVAL_TIMEOUT_MS = 3000;
// 新しい粒が薄く現れる（ミリ秒）。
export const GRAIN_APPEAR_MS = 400;
// 着地で端末を震わせる長さ（ミリ秒）。navigator.vibrate がある端末（Android など）だけ。
export const LANDING_VIBRATE_MS = 15;

// 写真（FE-12）。形式と上限は DEC-08（docs/api/v1/uploads.md）。縮める大きさ・画質・目標のサイズは仮の値。

// 長い辺をこの大きさ（px）まで縮める（要件定義書の「約1080px」。長い辺とするのは仮）。
export const IMAGE_MAX_EDGE_PX = 1080;
// 書き出すときの画質。目標のサイズ以下になるまで、前から順に試す。
export const IMAGE_QUALITY_STEPS = [0.8, 0.7, 0.6, 0.5] as const;
// 目標のサイズ（バイト。要件定義書の「150KB前後」）。最後の画質でも超えたら、そのまま使う。
export const IMAGE_TARGET_BYTES = 150 * 1024;
// アップロード（署名付き URL への PUT）を待つ長さ（ミリ秒）。
export const UPLOAD_TIMEOUT_MS = 30_000;

// 音声（FE-13）。長さ（15 秒）・ビットレート・上限は要件定義書と DEC-08 の値で、lib/post/audio.ts に置く。

// 録音中の経過時間の表示を更新する間隔（ミリ秒）。
export const RECORDING_TICK_MS = 200;
