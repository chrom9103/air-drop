"use client";

import { useEffect, useState, useSyncExternalStore } from "react";
import {
  type GeolocationPermission,
  type GeolocationState,
  isGeolocationSupported,
  toErrorState,
  toPermission,
  toReadyState,
  WATCH_OPTIONS,
} from "@/lib/geolocation/state";

// 位置は個人情報なので、console や localStorage に出さない（docs/logging-and-errors.md）。

function subscribeNothing() {
  return () => {};
}

function getSupportedSnapshot() {
  return isGeolocationSupported({
    isSecureContext: window.isSecureContext,
    geolocation: navigator.geolocation,
  });
}

// サーバーでは navigator がないので、判定しない。
function getServerSupportedSnapshot() {
  return null;
}

// 現在地を watchPosition で監視する。
// enabled が true になるまで監視を始めない。許可のダイアログは監視を始めたときに出るので、
// 画面は使い道を説明してから（A3）enabled を true にする。
// 誤差の上限の判定はしない。使う画面で行う。
export function useGeolocation(enabled: boolean): GeolocationState {
  const supported = useSyncExternalStore(
    subscribeNothing,
    getSupportedSnapshot,
    getServerSupportedSnapshot,
  );
  const [watched, setWatched] = useState<GeolocationState>({
    status: "locating",
  });

  useEffect(() => {
    if (!enabled || !supported) return;

    const id = navigator.geolocation.watchPosition(
      (pos) => setWatched(toReadyState(pos)),
      (err) => setWatched((prev) => toErrorState(err, prev)),
      WATCH_OPTIONS,
    );

    // 画面を離れたり enabled が false になったりしたら、監視を止める。
    return () => {
      navigator.geolocation.clearWatch(id);
      setWatched({ status: "locating" });
    };
  }, [enabled, supported]);

  if (!enabled || supported === null) return { status: "idle" };
  if (!supported) return { status: "unsupported" };
  return watched;
}

// 位置情報の許可の状態を、ダイアログを出さずに読む。
// Permissions API がない、または失敗したときは unknown を返す。
export function useGeolocationPermission(): GeolocationPermission {
  const [permission, setPermission] =
    useState<GeolocationPermission>("unknown");

  useEffect(() => {
    if (!navigator.permissions) return;

    let active = true;
    let status: PermissionStatus | undefined;
    const onChange = () => {
      if (active && status) setPermission(toPermission(status.state));
    };

    navigator.permissions
      .query({ name: "geolocation" })
      .then((result) => {
        if (!active) return;
        status = result;
        setPermission(toPermission(result.state));
        result.addEventListener("change", onChange);
      })
      .catch(() => {
        // 取得できないときは unknown のままにする。
      });

    return () => {
      active = false;
      status?.removeEventListener("change", onChange);
    };
  }, []);

  return permission;
}
