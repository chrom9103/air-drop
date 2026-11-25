"use client";

import { useEffect, useState } from "react";

// いまの時刻（ミリ秒）を、intervalMs ごとと、画面が表に戻ったときに更新する。
// 残り寿命の表示など、時間とともに変わるものに使う。時刻は端末の時計。
export function useNow(intervalMs: number): number {
  const [now, setNow] = useState(() => Date.now());

  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now()), intervalMs);
    function onVisibilityChange() {
      if (document.visibilityState === "visible") setNow(Date.now());
    }
    document.addEventListener("visibilitychange", onVisibilityChange);
    return () => {
      window.clearInterval(timer);
      document.removeEventListener("visibilitychange", onVisibilityChange);
    };
  }, [intervalMs]);

  return now;
}
