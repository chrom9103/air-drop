"use client";

import { useSyncExternalStore } from "react";

function subscribe(listener: () => void) {
  window.addEventListener("online", listener);
  window.addEventListener("offline", listener);
  return () => {
    window.removeEventListener("online", listener);
    window.removeEventListener("offline", listener);
  };
}

function getSnapshot() {
  return navigator.onLine;
}

// サーバーでは分からないので、つながっているとみなす。
function getServerSnapshot() {
  return true;
}

// 端末がネットワークにつながっているか（navigator.onLine）。
// true でも通信できるとは限らない（つながっていても届かないことがある）。最終的には通信の結果で判断する。
export function useOnline(): boolean {
  return useSyncExternalStore(subscribe, getSnapshot, getServerSnapshot);
}
