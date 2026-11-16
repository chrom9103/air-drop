import type { GeolocationPermission } from "@/lib/geolocation/state";

// 初回の画面（A1〜A4）の順番。A1 と A2 は同じ「slides」の中で続けて出す（docs/pages/onboarding.md）。
// A4 はまだ作らない（API-01・CON-01 待ち）。
export type OnboardingScreen = "slides" | "location" | "guidelines";

// `/` を開いたときに、どの画面から始めるかを決める（docs/pages/index.md）。
// 未ログインなら A1 から。ログイン済みで位置情報が許可されていなければ A3。
// 許可されていれば、同意とニックネームの画面（A4）へ。
export function firstOnboardingScreen(env: {
  signedIn: boolean;
  locationPermission: GeolocationPermission;
}): OnboardingScreen {
  if (!env.signedIn) return "slides";
  return env.locationPermission === "granted" ? "guidelines" : "location";
}
