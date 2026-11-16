"use client";

import { useRef, useState } from "react";
import { Button } from "@/components/ui/button";
import { OnboardingFrame } from "./onboarding-frame";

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

// A1 ようこそ。3枚の説明を、指で左右にめくれる（docs/pages/onboarding.md）。
// 横スクロールと scroll-snap でめくる。最後は「次へ」「はじめる」のボタンで進む。
// 文字は A2〜A4 と同じ位置・同じ左そろえにして、画面が変わっても目線が動かないようにする。
export function WelcomeSlides({ onFinish }: WelcomeSlidesProps) {
  const trackRef = useRef<HTMLDivElement>(null);
  const [index, setIndex] = useState(0);
  const isLast = index === SLIDES.length - 1;

  // 指でめくった結果を、今の枚数として反映する。
  function handleScroll() {
    const track = trackRef.current;
    if (!track || track.clientWidth === 0) return;
    const i = Math.round(track.scrollLeft / track.clientWidth);
    const clamped = Math.min(Math.max(i, 0), SLIDES.length - 1);
    if (clamped !== index) setIndex(clamped);
  }

  // 「次へ」で、ひとつ右のスライドへ移す。動きを減らす設定のときは即時に移す。
  function next() {
    if (isLast) {
      onFinish();
      return;
    }
    const track = trackRef.current;
    if (track) {
      const reduce = window.matchMedia?.(
        "(prefers-reduced-motion: reduce)",
      ).matches;
      track.scrollTo({
        left: (index + 1) * track.clientWidth,
        behavior: reduce ? "auto" : "smooth",
      });
    }
  }

  return (
    <OnboardingFrame
      footer={
        <Button className="w-full" onClick={next}>
          {isLast ? "はじめる" : "次へ"}
        </Button>
      }
    >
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
            className="flex w-full shrink-0 snap-start flex-col gap-3 px-6 pt-10"
          >
            <h1 className="m-0 text-2xl font-bold leading-tight tracking-tight text-ink">
              {slide.title}
            </h1>
            <p className="m-0 text-[15px] leading-7 text-ink-sub">
              {slide.body}
            </p>
          </div>
        ))}
      </div>
    </OnboardingFrame>
  );
}
