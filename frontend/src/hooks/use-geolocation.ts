"use client";

import { useEffect, useState, useSyncExternalStore } from "react";
import {
  type GeolocationPermission,
  type GeolocationState,
  isGeolocationSupported,
  toPermission,
} from "@/lib/geolocation/state";
import {
  createGeolocationStore,
  type GeolocationStore,
} from "@/lib/geolocation/store";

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

// タブの中で 1 つだけ作り、すべての useGeolocation で共有する。
// navigator に触るので、ブラウザで対応しているときだけ作る。
let store: GeolocationStore | null = null;

function getStore(): GeolocationStore {
  store ??= createGeolocationStore(navigator.geolocation);
  return store;
}

const LOCATING: GeolocationState = { status: "locating" };

function subscribeWatched(listener: () => void) {
  return getSupportedSnapshot() ? getStore().subscribe(listener) : () => {};
}

function getWatchedSnapshot() {
  return getSupportedSnapshot() ? getStore().getSnapshot() : LOCATING;
}

function getServerWatchedSnapshot() {
  return LOCATING;
}

// 現在地を watchPosition で監視する。
// 監視は 1 本だけで、複数の画面から呼んでも同じ状態を返す。
// enabled が true の画面が 1 つ以上あるあいだだけ監視し、なくなったら止める。
// 許可のダイアログは監視を始めたときに出るので、画面は使い道を説明してから（A3）enabled を true にする。
// 誤差の上限の判定はしない。使う画面で行う。
export function useGeolocation(enabled: boolean): GeolocationState {
  const supported = useSyncExternalStore(
    subscribeNothing,
    getSupportedSnapshot,
    getServerSupportedSnapshot,
  );
  const watched = useSyncExternalStore(
    subscribeWatched,
    getWatchedSnapshot,
    getServerWatchedSnapshot,
  );

  useEffect(() => {
    if (!enabled || !supported) return;
    // 画面を離れたり enabled が false になったりしたら、使い終わりを伝える。
    return getStore().acquire();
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
