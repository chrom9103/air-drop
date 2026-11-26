"use client";

import { useEffect, useSyncExternalStore } from "react";
import { fetchMe } from "@/lib/me/api";
import { type O2Tank, o2Tank } from "@/lib/me/tank";

function getServerSnapshot(): O2Tank | null {
  return null;
}

// O2 タンクの状態（src/lib/me/tank.ts）を読む。
// 地図を開いたときと、画面が表に戻ったときに GET /v1/me で読み直す（docs/api/v1/me.md で、地図の画面でも呼ぶことになっている）。
// 読めなければ前の状態のまま（はじめは null で、タンクを出さない。理由の表示は、状態の表示のタスク FE-18）。
// 401 のときは onLoginRequired を呼ぶ。
export function useO2Tank(onLoginRequired: () => void): O2Tank | null {
  useEffect(() => {
    let active = true;
    function load() {
      const mark = o2Tank.mark();
      void fetchMe().then((r) => {
        if (!active) return;
        if (r.ok) {
          o2Tank.setIfUnchanged(r.me.o2, mark);
          return;
        }
        if (r.code === "unauthorized") onLoginRequired();
      });
    }
    function onVisibilityChange() {
      if (document.visibilityState === "visible") load();
    }
    load();
    document.addEventListener("visibilitychange", onVisibilityChange);
    return () => {
      active = false;
      document.removeEventListener("visibilitychange", onVisibilityChange);
    };
  }, [onLoginRequired]);

  return useSyncExternalStore(
    o2Tank.subscribe,
    o2Tank.getSnapshot,
    getServerSnapshot,
  );
}
