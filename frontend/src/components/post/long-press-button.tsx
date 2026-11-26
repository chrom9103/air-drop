"use client";

import { useReducedMotion } from "motion/react";
import { useEffect, useId, useRef, useState } from "react";
import { joinClassNames } from "@/components/ui/class-names";
import { createLongPress, type LongPress } from "@/lib/post/long-press";

// リングの円周（半径 46）。
const RING_RADIUS = 46;
const RING_LENGTH = 2 * Math.PI * RING_RADIUS;

type LongPressButtonProps = {
  durationMs: number;
  // 位置が悪いときなど。理由は describedBy の要素に書く。
  disabled: boolean;
  // 送っている途中。リングを満たしたまま、押せなくする。
  sending: boolean;
  // ボタンの下に出す文言（「長押しで落とす」など）。
  label: string;
  // 押せない理由など、ボタンの説明に加える要素の id。
  describedBy?: string;
  onComplete: () => void;
  // 長押しの代わりの道（確かめのモーダル）。
  onAlternative: () => void;
};

// 「長押しで落とす」ボタン（デザインキャンバス「C1 プレビュー：長押しで落とす」）。
// 押している間リングが満ち、満ちたら onComplete。途中で離したら取り消す（何も送らない）。
// キーボードや読み上げ機能から押されたとき（pointerdown を経ない click）は onAlternative（lib/post/long-press.ts）。
// 動きを減らす設定のときは、リングを滑らかに満たさず、満ちたときにだけ満たす。長さは変えない。
// しずくに縮んで落ちる演出（C2）は、呼び出し側の post-preview.tsx で流す。
export function LongPressButton({
  durationMs,
  disabled,
  sending,
  label,
  describedBy,
  onComplete,
  onAlternative,
}: LongPressButtonProps) {
  const reduceMotion = useReducedMotion();
  const [pressing, setPressing] = useState(false);
  const hintId = useId();
  // 最新の呼び出し先を、作り直さずに使う。
  const callbacksRef = useRef({ onComplete, onAlternative });
  useEffect(() => {
    callbacksRef.current = { onComplete, onAlternative };
  }, [onComplete, onAlternative]);

  // 判定（lib/post/long-press.ts）は、最初に使うとき（イベントや effect の中）に 1 回だけ作る。
  // 呼び出し先は callbacksRef から読むので、作り直さない。
  const pressRef = useRef<LongPress | null>(null);
  function press(): LongPress {
    pressRef.current ??= createLongPress(
      durationMs,
      {
        onStart: () => setPressing(true),
        onCancel: () => setPressing(false),
        onComplete: () => {
          setPressing(false);
          callbacksRef.current.onComplete();
        },
        onAlternative: () => callbacksRef.current.onAlternative(),
      },
      {
        set: (callback, ms) => window.setTimeout(callback, ms),
        clear: (handle) => window.clearTimeout(handle as number),
      },
    );
    return pressRef.current;
  }

  // 押せなくなったり、画面を離れたりしたら、押している途中を取り消す。
  useEffect(() => {
    if (disabled || sending) pressRef.current?.reset();
  }, [disabled, sending]);
  useEffect(() => () => pressRef.current?.reset(), []);

  const inactive = disabled || sending;
  // 満ちているか。送っている間は満たしたままにする。
  const filled = sending || (pressing && !reduceMotion);
  const caption = sending
    ? "置いています…"
    : pressing
      ? "そのまま押し続けてください"
      : label;

  return (
    <div className="flex flex-col items-center gap-2.5">
      <button
        type="button"
        disabled={inactive}
        aria-label="Dropを置く"
        aria-describedby={[hintId, describedBy].filter(Boolean).join(" ")}
        onPointerDown={(e) => {
          if (e.button !== 0) return;
          // 指がボタンの外へずれても、離すまでこのボタンで受ける。
          e.currentTarget.setPointerCapture(e.pointerId);
          press().pointerDown();
        }}
        onPointerUp={() => press().pointerUp()}
        onPointerCancel={() => press().pointerCancel()}
        onPointerLeave={() => press().pointerCancel()}
        onClick={() => press().click()}
        // 長押しで出るメニュー（コピーなど）を出さない。
        onContextMenu={(e) => e.preventDefault()}
        // 押せないときは 40% にして影を消す（visual-design.md 2.6）。送っている間は満ちたリングを見せる。
        className={joinClassNames(
          "relative flex size-26 touch-none items-center justify-center rounded-full bg-white text-primary select-none [-webkit-touch-callout:none]",
          inactive
            ? null
            : "cursor-pointer shadow-fab focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary",
          disabled && !sending ? "opacity-40" : null,
        )}
      >
        <svg
          width="104"
          height="104"
          viewBox="0 0 104 104"
          aria-hidden="true"
          className="absolute inset-0"
        >
          <circle
            cx="52"
            cy="52"
            r={RING_RADIUS}
            fill="none"
            stroke="var(--color-divider)"
            strokeWidth="6"
          />
          <circle
            cx="52"
            cy="52"
            r={RING_RADIUS}
            fill="none"
            stroke="var(--color-primary)"
            strokeWidth="6"
            strokeLinecap="round"
            transform="rotate(-90 52 52)"
            strokeDasharray={RING_LENGTH}
            strokeDashoffset={filled ? 0 : RING_LENGTH}
            style={{
              transition:
                pressing && !reduceMotion
                  ? `stroke-dashoffset ${durationMs}ms linear`
                  : "none",
            }}
          />
        </svg>
        <svg
          width="32"
          height="36"
          viewBox="0 0 120 120"
          aria-hidden="true"
          fill="var(--color-drop)"
          fillOpacity="0.25"
          stroke="var(--color-primary)"
          strokeWidth="10"
          strokeLinejoin="round"
        >
          <path d="M60 10 C60 10 30 46 30 68 A30 30 0 0 0 90 68 C90 46 60 10 60 10 Z" />
        </svg>
      </button>
      <p
        role={sending ? "status" : undefined}
        className={
          disabled && !sending
            ? "m-0 rounded-[14px] bg-white px-3.5 py-1 text-sm font-bold opacity-40"
            : "m-0 rounded-[14px] bg-white px-3.5 py-1 text-sm font-bold"
        }
      >
        {caption}
      </p>
      <p id={hintId} className="m-0 text-xs text-ink-sub">
        {sending ? (
          "そのままお待ちください"
        ) : (
          <>
            指を離すと取り消せます
            {/* 指での長押しができない人向けの案内。読み上げ機能・キーボードでは、確かめのモーダルが開く。 */}
            <span className="sr-only">
              。読み上げ機能やキーボードで押したときは、確かめてから置けます
            </span>
          </>
        )}
      </p>
    </div>
  );
}
