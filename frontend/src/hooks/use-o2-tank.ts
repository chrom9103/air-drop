"use client";

import { useEffect, useSyncExternalStore } from "react";
import { fetchMe } from "@/lib/me/api";
import { type O2Tank, o2Tank } from "@/lib/me/tank";

function getServerSnapshot(): O2Tank | null {
  return null;
}

// GET /v1/me でタンクの状態を読み直し、o2Tank に入れる。
// 読んでいる途中で set されたら（O2 を送ったなど）、古い応答では上書きしない。
// 読めなければ前の状態のまま。401 のときは onLoginRequired を呼ぶ。
// isActive が false を返したら、結果を捨てる（画面を離れたとき）。
export function reloadO2Tank(
  onLoginRequired: () => void,
  isActive: () => boolean = () => true,
): void {
  const mark = o2Tank.mark();
  void fetchMe().then((r) => {
    if (!isActive()) return;
    if (r.ok) {
      o2Tank.setIfUnchanged(r.me.o2, mark);
      return;
    }
    if (r.code === "unauthorized") onLoginRequired();
  });
}

// タンクの状態を読むだけ（読み直さない）。O2 ボタン（FE-10）で使う。
export function useO2TankState(): O2Tank | null {
  return useSyncExternalStore(
    o2Tank.subscribe,
    o2Tank.getSnapshot,
    getServerSnapshot,
  );
}

// O2 タンクの状態（src/lib/me/tank.ts）を読む。
// 地図を開いたときと、画面が表に戻ったときに GET /v1/me で読み直す（docs/api/v1/me.md で、地図の画面でも呼ぶことになっている）。
// 読めなければ前の状態のまま（はじめは null で、タンクを出さない。理由の表示は、状態の表示のタスク FE-18）。
// 401 のときは onLoginRequired を呼ぶ。
export function useO2Tank(onLoginRequired: () => void): O2Tank | null {
  useEffect(() => {
    let active = true;
    const isActive = () => active;
    function onVisibilityChange() {
      if (document.visibilityState === "visible") {
        reloadO2Tank(onLoginRequired, isActive);
      }
    }
    reloadO2Tank(onLoginRequired, isActive);
    document.addEventListener("visibilitychange", onVisibilityChange);
    return () => {
      active = false;
      document.removeEventListener("visibilitychange", onVisibilityChange);
    };
  }, [onLoginRequired]);

  return useO2TankState();
}
