"use client";

import { useCallback, useEffect, useReducer, useRef } from "react";
import {
  DROP_WAIT_NOTICE_MS,
  GRAIN_APPEAR_MS,
  MARKER_ARRIVAL_TIMEOUT_MS,
} from "@/lib/post/config";
import {
  type DropMotionState,
  dropMotionReducer,
  INITIAL_DROP_MOTION,
  phaseDuration,
} from "@/lib/post/drop-motion";

// 送信の状態（components/post/post-preview.tsx の PlaceStatus の kind）。
type SendKind = "idle" | "sending" | "placed" | "failed";

// 落とす演出（C2）の段階を、送信の状態に合わせて進める（段階の移り変わりは lib/post/drop-motion.ts）。
// - 送り始めたら演出を始め、成功・失敗を伝える。送るのをやめたら（sending から idle）プレビューに戻す。
// - 段階ごとの時間、粒が届くのを待つ時間、「置いています…」を出すまでの時間を数える。
// reduced は、送り始めたときの動きを減らす設定。grainArrived は、置いた粒が届いたときに呼ぶ。
export function useDropMotion(
  sendKind: SendKind,
  reduced: boolean,
): { motion: DropMotionState; grainArrived: () => void } {
  const [motion, dispatch] = useReducer(dropMotionReducer, INITIAL_DROP_MOTION);
  const prevKindRef = useRef(sendKind);

  useEffect(() => {
    const prev = prevKindRef.current;
    prevKindRef.current = sendKind;
    if (prev === sendKind) return;
    if (sendKind === "sending") dispatch({ type: "start", reduced });
    else if (sendKind === "placed") dispatch({ type: "succeeded" });
    else if (prev === "sending" && sendKind === "failed")
      dispatch({ type: "failed" });
    else if (prev === "sending" && sendKind === "idle")
      dispatch({ type: "cancel" });
    // placed から idle（閉じたあと）は、閉じる途中のカードを出し直さないように、そのままにする。
  }, [sendKind, reduced]);

  const duration = phaseDuration(motion);
  useEffect(() => {
    if (duration === null) return;
    const timer = window.setTimeout(
      () => dispatch({ type: "elapsed" }),
      duration,
    );
    return () => window.clearTimeout(timer);
  }, [motion.phase, duration]);

  const waiting = motion.phase === "hover";
  useEffect(() => {
    if (!waiting) return;
    const timer = window.setTimeout(
      () => dispatch({ type: "waitedLong" }),
      DROP_WAIT_NOTICE_MS,
    );
    return () => window.clearTimeout(timer);
  }, [waiting]);

  const succeeded = motion.response === "ok";
  useEffect(() => {
    if (!succeeded) return;
    const timer = window.setTimeout(
      () => dispatch({ type: "grainTimedOut" }),
      MARKER_ARRIVAL_TIMEOUT_MS,
    );
    return () => window.clearTimeout(timer);
  }, [succeeded]);

  const showing = motion.grain === "showing";
  useEffect(() => {
    if (!showing) return;
    const timer = window.setTimeout(
      () => dispatch({ type: "grainShown" }),
      GRAIN_APPEAR_MS,
    );
    return () => window.clearTimeout(timer);
  }, [showing]);

  const grainArrived = useCallback(
    () => dispatch({ type: "grainArrived" }),
    [],
  );
  return { motion, grainArrived };
}
