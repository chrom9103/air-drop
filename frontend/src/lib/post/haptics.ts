import { LANDING_VIBRATE_MS } from "./config";

// しずくが着地したときに、端末を短く震わせる（C2、FE-14）。
// navigator.vibrate がある端末（Android の Chrome など）だけ。iOS の Safari にはないので何もしない。
// 動きを減らす設定のときも震わせる（設定は画面の動きについてのもので、振動とは別のため）。
export function vibrateLanding(): void {
  if (typeof navigator === "undefined") return;
  if (typeof navigator.vibrate !== "function") return;
  navigator.vibrate(LANDING_VIBRATE_MS);
}
