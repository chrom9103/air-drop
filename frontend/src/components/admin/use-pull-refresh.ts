"use client";

import { type RefObject, useEffect, useRef, useState } from "react";
import { pullOffset, shouldRefresh } from "@/lib/admin/pull-refresh";

// 一覧の先頭で下に引っぱると、読み直す（FAm1）。返すのは一覧を下げる距離と、離すと読み直すか。
// ブラウザ自身の引っぱって読み直す動きは、一覧の overscroll-behavior: contain で止める。
// 指の位置を見るだけで preventDefault はしない（スクロールを妨げないため）。
export function usePullRefresh(
  ref: RefObject<HTMLElement | null>,
  onRefresh: () => void,
  enabled: boolean,
): { offset: number; ready: boolean } {
  const [offset, setOffset] = useState(0);
  const startY = useRef<number | null>(null);
  const offsetRef = useRef(0);
  const refreshRef = useRef(onRefresh);

  useEffect(() => {
    refreshRef.current = onRefresh;
  }, [onRefresh]);

  useEffect(() => {
    const el = ref.current;
    if (!el || !enabled) return;

    const update = (value: number) => {
      offsetRef.current = value;
      setOffset(value);
    };
    const onStart = (e: TouchEvent) => {
      startY.current =
        el.scrollTop <= 0 && e.touches.length === 1
          ? e.touches[0].clientY
          : null;
    };
    const onMove = (e: TouchEvent) => {
      if (startY.current === null) return;
      if (el.scrollTop > 0) {
        startY.current = null;
        update(0);
        return;
      }
      update(pullOffset(e.touches[0].clientY - startY.current));
    };
    const onEnd = () => {
      if (startY.current === null) return;
      startY.current = null;
      if (shouldRefresh(offsetRef.current)) refreshRef.current();
      update(0);
    };

    el.addEventListener("touchstart", onStart, { passive: true });
    el.addEventListener("touchmove", onMove, { passive: true });
    el.addEventListener("touchend", onEnd);
    el.addEventListener("touchcancel", onEnd);
    return () => {
      el.removeEventListener("touchstart", onStart);
      el.removeEventListener("touchmove", onMove);
      el.removeEventListener("touchend", onEnd);
      el.removeEventListener("touchcancel", onEnd);
      startY.current = null;
      offsetRef.current = 0;
    };
  }, [ref, enabled]);

  return { offset: enabled ? offset : 0, ready: shouldRefresh(offset) };
}
