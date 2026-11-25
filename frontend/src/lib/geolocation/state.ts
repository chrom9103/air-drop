// 位置情報の状態の型と、ブラウザの値からの変換。
// navigator に触らない純粋な関数だけを置き、フック（src/hooks/use-geolocation.ts）から使う。
// 位置は個人情報なので、console や localStorage に出さない（docs/logging-and-errors.md）。

// 画面で使う現在地。API の position（accuracy_m）への変換は API クライアントの側で行う。
export type GeoPosition = {
  lat: number;
  lng: number;
  // 誤差（メートル）。coords.accuracy をそのまま入れる。
  accuracyM: number;
  // 位置を取得した時刻（ミリ秒）。
  timestamp: number;
  // 進行方向（度。北が 0 で時計回り）。止まっているときや分からないときは null（NaN も null にする）。
  // 地図の現在地の矢印の向きに使う（visual-design.md 3.2）。
  heading: number | null;
};

export type GeolocationErrorReason = "denied" | "unavailable" | "timeout";

export type GeolocationState =
  // 画面がまだ監視を始めていない。
  | { status: "idle" }
  // Geolocation API がない、または HTTPS でない。
  | { status: "unsupported" }
  // 監視を始めて、最初の位置を待っている。
  | { status: "locating" }
  | { status: "ready"; position: GeoPosition }
  // 取得に失敗した。denied 以外では、直前の位置を lastPosition に残す。
  | {
      status: "error";
      reason: GeolocationErrorReason;
      lastPosition?: GeoPosition;
    };

// 許可の状態。Permissions API で取得できないときは unknown。
export type GeolocationPermission = "granted" | "denied" | "prompt" | "unknown";

// watchPosition に渡すオプション。要件定義書に値がないため仮の値。
// timeout を指定しないと既定値（Infinity）になり、測位できないときに locating のまま待ち続けるので、
// 時間を区切って timeout のエラーにする。
export const WATCH_OPTIONS: PositionOptions = {
  enableHighAccuracy: true,
  maximumAge: 0,
  timeout: 15_000,
};

// GeolocationPositionError の code。Node には定数がないので値で持つ。
const PERMISSION_DENIED = 1;
const POSITION_UNAVAILABLE = 2;
const TIMEOUT = 3;

type PositionLike = Pick<GeolocationPosition, "timestamp"> & {
  coords: Pick<
    GeolocationCoordinates,
    "latitude" | "longitude" | "accuracy" | "heading"
  >;
};

export function toReadyState(pos: PositionLike): GeolocationState {
  return {
    status: "ready",
    position: {
      lat: pos.coords.latitude,
      lng: pos.coords.longitude,
      accuracyM: pos.coords.accuracy,
      timestamp: pos.timestamp,
      heading: toHeading(pos.coords.heading),
    },
  };
}

// coords.heading は、止まっているときに NaN、分からないときに null になる（推定。MDN による）。
// どちらも null にそろえ、0〜360 の範囲外の値も null にする。
function toHeading(heading: number | null): number | null {
  if (heading === null || !Number.isFinite(heading)) return null;
  if (heading < 0 || heading > 360) return null;
  return heading;
}

export function toErrorState(
  err: Pick<GeolocationPositionError, "code">,
  prev: GeolocationState,
): GeolocationState {
  const reason = toErrorReason(err.code);
  if (reason === "denied") {
    return { status: "error", reason };
  }

  const lastPosition = lastPositionOf(prev);
  return lastPosition
    ? { status: "error", reason, lastPosition }
    : { status: "error", reason };
}

function toErrorReason(code: number): GeolocationErrorReason {
  switch (code) {
    case PERMISSION_DENIED:
      return "denied";
    case TIMEOUT:
      return "timeout";
    case POSITION_UNAVAILABLE:
    default:
      return "unavailable";
  }
}

function lastPositionOf(state: GeolocationState): GeoPosition | undefined {
  if (state.status === "ready") return state.position;
  if (state.status === "error") return state.lastPosition;
  return undefined;
}

export function toPermission(state: string): GeolocationPermission {
  switch (state) {
    case "granted":
    case "denied":
    case "prompt":
      return state;
    default:
      return "unknown";
  }
}

// スマホの位置情報は HTTPS でないと使えないので、isSecureContext も見る。
export function isGeolocationSupported(env: {
  isSecureContext: boolean;
  geolocation?: unknown;
}): boolean {
  return env.isSecureContext && env.geolocation != null;
}
