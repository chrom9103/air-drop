import { type GeolocationPermission, toPermission } from "./state";

// Permissions API で位置情報の許可の状態を読む。対応していないブラウザでは unknown。
// 位置そのものは扱わないので、ここでは状態だけを返す。
export async function readLocationPermission(): Promise<GeolocationPermission> {
  try {
    const status = await navigator.permissions.query({ name: "geolocation" });
    return toPermission(status.state);
  } catch {
    return "unknown";
  }
}
