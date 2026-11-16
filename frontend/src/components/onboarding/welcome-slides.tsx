"use client";

import { useRef, useState } from "react";
import { Button } from "@/components/ui/button";

const SLIDES = [
  {
    title: "AirDrop",
    body: "相模原キャンパスの中だけで使える、時間限定の「その場に置いていく」SNSです。",
  },
  {
    title: "置く・拾う",
    body: "今いる場所にテキストや写真、音声を置けます。25m以内に近づくと、置かれたものを拾って読めます。",
  },
  {
    title: "O2",
    body: "気に入ったDropにO2を送ると、寿命が3時間延びます。O2の数は、ほかの人には見えません。",
  },
] as const;

type WelcomeSlidesProps = {
  // 最後の説明の次に呼ぶ（A2 のログインへ進む）。
  onFinish: () => void;
};

// A1 ようこそ。3枚の説明をめくる（docs/pages/onboarding.md）。
// 横スクロール＋scroll-snap で、指で左右にめくれる。ボタンと点でも移動できる。
// 戻るボタンは 1 枚目でも同じ場所を空けて隠す（ボタンが出たり消えたりして、次へがずれないように）。
export function WelcomeSlides({ onFinish }: WelcomeSlidesProps) {
  const trackRef = useRef<HTMLDivElement>(null);
  const [index, setIndex] = useState(0);
  const isLast = index === SLIDES.length - 1;

  function goTo(i: number) {
    const track = trackRef.current;
    if (track) {
      const reduce = window.matchMedia?.(
        "(prefers-reduced-motion: reduce)",
      ).matches;
      track.scrollTo({
        left: i * track.clientWidth,
        behavior: reduce ? "auto" : "smooth",
      });
    }
    setIndex(i);
  }

  // 指でめくった結果を、今の枚数として反映する。
  function handleScroll() {
    const track = trackRef.current;
    if (!track || track.clientWidth === 0) return;
    const i = Math.round(track.scrollLeft / track.clientWidth);
    const clamped = Math.min(Math.max(i, 0), SLIDES.length - 1);
    if (clamped !== index) setIndex(clamped);
  }

  return (
    <section className="flex min-h-dvh w-full flex-col pt-16 pb-[max(32px,env(safe-area-inset-bottom))]">
      <div
        ref={trackRef}
        onScroll={handleScroll}
        role="region"
        aria-roledescription="カルーセル"
        aria-label="AirDropの説明"
        className="flex flex-1 snap-x snap-mandatory overflow-x-auto overscroll-x-contain [scrollbar-width:none] [&::-webkit-scrollbar]:hidden"
      >
        {SLIDES.map((slide, i) => (
          <div
            key={slide.title}
            role="group"
            aria-roledescription="スライド"
            aria-label={`${SLIDES.length}枚中${i + 1}枚目`}
            className="flex w-full shrink-0 snap-center flex-col justify-center gap-4 px-6 text-center"
          >
            <h1 className="m-0 text-3xl font-bold tracking-tight text-ink">
              {slide.title}
            </h1>
            <p className="m-0 text-base leading-7 text-ink-sub">{slide.body}</p>
          </div>
        ))}
      </div>

      <div className="flex flex-col items-center gap-6 px-6">
        <div
          role="group"
          aria-label="説明のページ"
          className="flex items-center"
        >
          {SLIDES.map((slide, i) => (
            <button
              key={slide.title}
              type="button"
              aria-label={`${i + 1}枚目へ`}
              aria-current={i === index ? "step" : undefined}
              onClick={() => goTo(i)}
              className="flex h-11 w-11 cursor-pointer items-center justify-center rounded-full focus-visible:outline-2 focus-visible:outline-primary"
            >
              <span
                aria-hidden="true"
                className={
                  i === index
                    ? "h-2 w-6 rounded-full bg-primary"
                    : "h-2 w-2 rounded-full bg-handle"
                }
              />
            </button>
          ))}
        </div>

        <div className="grid w-full grid-cols-2 gap-3">
          <Button
            variant="secondary"
            className={index === 0 ? "invisible" : undefined}
            onClick={() => goTo(Math.max(index - 1, 0))}
          >
            戻る
          </Button>
          <Button onClick={() => (isLast ? onFinish() : goTo(index + 1))}>
            {isLast ? "はじめる" : "次へ"}
          </Button>
        </div>
      </div>
    </section>
  );
}
