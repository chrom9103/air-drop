// キャンパスの境界（campus.boundary）を地図で使う形にする（FE-06）。
// navigator や MapLibre に触らない純粋な関数だけを置く。

export type Position = [lng: number, lat: number];
type Ring = Position[];
type PolygonCoords = Ring[];

export type CampusBoundary = {
  type: "MultiPolygon";
  coordinates: PolygonCoords[];
};

export type Bounds = [southWest: Position, northEast: Position];

// 幕の外枠。Web メルカトルで描ける緯度の範囲（約 ±85.05°）より少し内側にする。
const WORLD_RING: Ring = [
  [-180, -85],
  [180, -85],
  [180, 85],
  [-180, 85],
  [-180, -85],
];

// 緯度 1 度あたりの距離（m）。地球を球とみなした概算。
const METERS_PER_DEGREE = 111_320;

// supabase-js で読んだ boundary を、GeoJSON の MultiPolygon として確かめる。
// Polygon は MultiPolygon にそろえる。形が違えば null を返す（地図は境界なしで出す）。
export function parseCampusBoundary(value: unknown): CampusBoundary | null {
  if (!isRecord(value)) return null;
  if (value.type === "MultiPolygon" && isPolygonList(value.coordinates)) {
    return { type: "MultiPolygon", coordinates: value.coordinates };
  }
  if (value.type === "Polygon" && isPolygon(value.coordinates)) {
    return { type: "MultiPolygon", coordinates: [value.coordinates] };
  }
  return null;
}

// 境界を囲む最小の四角形。
export function boundsOf(boundary: CampusBoundary): Bounds {
  let west = Infinity;
  let south = Infinity;
  let east = -Infinity;
  let north = -Infinity;
  for (const polygon of boundary.coordinates) {
    for (const [lng, lat] of polygon[0]) {
      west = Math.min(west, lng);
      east = Math.max(east, lng);
      south = Math.min(south, lat);
      north = Math.max(north, lat);
    }
  }
  return [
    [west, south],
    [east, north],
  ];
}

// 四角形を、まわりに meters だけ広げる（地図を動かせる範囲に使う）。
// 経度の幅は緯度によって変わるので、四角形の中央の緯度で換算する。
export function expandBounds(bounds: Bounds, meters: number): Bounds {
  const [[west, south], [east, north]] = bounds;
  const dLat = meters / METERS_PER_DEGREE;
  const midLat = ((south + north) / 2) * (Math.PI / 180);
  const dLng = meters / (METERS_PER_DEGREE * Math.cos(midLat));
  return [
    [west - dLng, south - dLat],
    [east + dLng, north + dLat],
  ];
}

// キャンパスの外側を覆う幕（visual-design.md 1 章）。
// 世界全体の四角形に、キャンパスの形の穴を開ける。キャンパスの中の穴（範囲外の場所）は、幕の側の島にする。
// 向きは RFC 7946 にそろえる（外側の輪は反時計回り、穴は時計回り）。
export function outsideMask(boundary: CampusBoundary): {
  type: "MultiPolygon";
  coordinates: PolygonCoords[];
} {
  const holes = boundary.coordinates.map((polygon) => clockwise(polygon[0]));
  const islands = boundary.coordinates.flatMap((polygon) =>
    polygon.slice(1).map((inner) => [counterClockwise(inner)]),
  );
  return {
    type: "MultiPolygon",
    coordinates: [[counterClockwise(WORLD_RING), ...holes], ...islands],
  };
}

// 輪の符号付き面積の 2 倍（経度・緯度の平面として）。正なら反時計回り。
function signedArea(ring: Ring): number {
  let sum = 0;
  for (let i = 0; i < ring.length - 1; i++) {
    const [x1, y1] = ring[i];
    const [x2, y2] = ring[i + 1];
    sum += x1 * y2 - x2 * y1;
  }
  return sum;
}

function counterClockwise(ring: Ring): Ring {
  return signedArea(ring) >= 0 ? ring : [...ring].reverse();
}

function clockwise(ring: Ring): Ring {
  return signedArea(ring) <= 0 ? ring : [...ring].reverse();
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null;
}

function isPosition(value: unknown): value is Position {
  return (
    Array.isArray(value) &&
    value.length >= 2 &&
    value.every((n) => typeof n === "number" && Number.isFinite(n))
  );
}

// 閉じた輪（4 点以上で、最初と最後が同じ点）。
function isRing(value: unknown): value is Ring {
  if (!Array.isArray(value) || value.length < 4) return false;
  if (!value.every(isPosition)) return false;
  const first = value[0];
  const last = value[value.length - 1];
  return first[0] === last[0] && first[1] === last[1];
}

function isPolygon(value: unknown): value is PolygonCoords {
  return Array.isArray(value) && value.length >= 1 && value.every(isRing);
}

function isPolygonList(value: unknown): value is PolygonCoords[] {
  return Array.isArray(value) && value.length >= 1 && value.every(isPolygon);
}
