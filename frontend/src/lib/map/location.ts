// 地図に出す現在地（FE-06）。navigator や MapLibre に触らない純粋な関数だけを置く。
// 位置は個人情報なので、console や localStorage に出さない（docs/logging-and-errors.md）。

import type { GeoPosition, GeolocationState } from "@/lib/geolocation/state";
import type { CampusBoundary, Position } from "./campus";

// 緯度 1 度あたりの距離（m）。地球を球とみなした概算（campus.ts と同じ）。
const METERS_PER_DEGREE = 111_320;

// 円を多角形にするときの角の数。
const CIRCLE_STEPS = 64;

// 位置情報の状態から、地図に出す位置を決める。出さないときは null。
// - ready：その位置を出す。
// - timeout・unavailable で直前の位置があるとき：直前の位置を出し続ける（印が点いたり消えたりしないように）。
// - それ以外（locating、denied、直前の位置がない）：出さない。
// 誤差が上限を超えていても、そのまま出す。取れない・拒否・誤差が大きいことを知らせるのは FE-18。
export function displayedPosition(state: GeolocationState): GeoPosition | null {
  if (state.status === "ready") return state.position;
  if (state.status === "error" && state.reason !== "denied") {
    return state.lastPosition ?? null;
  }
  return null;
}

// 矢印の向き（visual-design.md 3.2）。新しい向きが出なければ、最後の向きを保つ。
// 一度も向きが出ていなければ null（印は円で出す）。
export function nextHeading(
  last: number | null,
  heading: number | null,
): number | null {
  return heading ?? last;
}

// 中心から半径 radiusM（m）の円を、GeoJSON の Polygon の輪（反時計回り）にする。
// 経度の幅は中心の緯度で換算する。キャンパスほどの狭い範囲なら、ずれは無視できる（推定）。
export function circleRing(center: Position, radiusM: number): Position[] {
  const [lng, lat] = center;
  const dLat = radiusM / METERS_PER_DEGREE;
  const dLng = radiusM / (METERS_PER_DEGREE * Math.cos((lat * Math.PI) / 180));
  const ring: Position[] = [];
  for (let i = 0; i < CIRCLE_STEPS; i++) {
    const angle = (i / CIRCLE_STEPS) * 2 * Math.PI;
    ring.push([lng + dLng * Math.cos(angle), lat + dLat * Math.sin(angle)]);
  }
  ring.push(ring[0]);
  return ring;
}

// 点がキャンパスの中にあるか（境界の線の上は、どちらになるか決めない）。
// 多角形のどれかの外側の輪の中にあり、その多角形の穴の中にはないとき、中にあるとする。
export function isInsideCampus(
  point: Position,
  boundary: CampusBoundary,
): boolean {
  return boundary.coordinates.some(
    ([outer, ...holes]) =>
      isInsideRing(point, outer) &&
      !holes.some((hole) => isInsideRing(point, hole)),
  );
}

// 点から右へ伸ばした線が、輪の辺と何回交わるかで判定する（偶数なら外）。
function isInsideRing([x, y]: Position, ring: Position[]): boolean {
  let inside = false;
  for (let i = 0, j = ring.length - 1; i < ring.length; j = i++) {
    const [xi, yi] = ring[i];
    const [xj, yj] = ring[j];
    if (yi > y !== yj > y && x < ((xj - xi) * (y - yi)) / (yj - yi) + xi) {
      inside = !inside;
    }
  }
  return inside;
}
