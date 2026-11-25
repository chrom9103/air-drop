// 2 点の距離と方位、B2（遠い粒）の距離と方角の表示（FE-09、docs/pages/map.md）。
// MapLibre やブラウザに依存しないので、node のテストで確かめる。
// 位置は個人情報なので、console や localStorage に出さない（docs/logging-and-errors.md）。

import { RANGE_RADIUS_M } from "./config";

export type LatLng = { lat: number; lng: number };

// 地球の半径（m）。球とみなした概算。キャンパスほどの距離なら十分（推定）。
const EARTH_RADIUS_M = 6_371_000;

function toRad(deg: number): number {
  return (deg * Math.PI) / 180;
}

// 2 点の距離（m）。haversine の式。
export function distanceM(a: LatLng, b: LatLng): number {
  const dLat = toRad(b.lat - a.lat);
  const dLng = toRad(b.lng - a.lng);
  const h =
    Math.sin(dLat / 2) ** 2 +
    Math.cos(toRad(a.lat)) * Math.cos(toRad(b.lat)) * Math.sin(dLng / 2) ** 2;
  return 2 * EARTH_RADIUS_M * Math.asin(Math.min(1, Math.sqrt(h)));
}

// from から to への方位（度。北が 0、時計回り、0 以上 360 未満）。
export function bearingDeg(from: LatLng, to: LatLng): number {
  const φ1 = toRad(from.lat);
  const φ2 = toRad(to.lat);
  const Δλ = toRad(to.lng - from.lng);
  const y = Math.sin(Δλ) * Math.cos(φ2);
  const x =
    Math.cos(φ1) * Math.sin(φ2) - Math.sin(φ1) * Math.cos(φ2) * Math.cos(Δλ);
  const deg = (Math.atan2(y, x) * 180) / Math.PI;
  return (deg + 360) % 360;
}

const COMPASS_8 = [
  "北",
  "北東",
  "東",
  "南東",
  "南",
  "南西",
  "西",
  "北西",
] as const;

export type Compass8 = (typeof COMPASS_8)[number];

// 方位を 8 方位にする。それぞれの方位の前後 22.5° を同じ方位とみなす。
export function compass8(deg: number): Compass8 {
  const normalized = ((deg % 360) + 360) % 360;
  return COMPASS_8[Math.round(normalized / 45) % 8];
}

// 距離の表示（案）。100m 未満は 10m 単位、1km 未満は 50m 単位で丸める。1km 以上は「1km 以上」。
// 丸めて 0m になるときは 10m とする（「約 0m」と出さないため）。
export function distanceLabel(meters: number): string {
  if (meters >= 1000) return "1km 以上";
  const step = meters < 100 ? 10 : 50;
  const rounded = Math.max(10, Math.round(meters / step) * step);
  if (rounded >= 1000) return "1km 以上";
  return `約 ${rounded}m`;
}

// 粒が拾える範囲にあるか。自分の誤差の円が、粒の 25m の円と重なる（距離 ≦ 25m ＋ 誤差。docs/pages/map.md）。
// 粒の位置はぼかした位置なので、サーバー（正確な位置で判定する）では範囲外になることがある。
export function isWithinCatchRange(
  distance: number,
  accuracyM: number,
): boolean {
  return distance <= RANGE_RADIUS_M + accuracyM;
}
