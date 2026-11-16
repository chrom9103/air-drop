"use client";

import { useState } from "react";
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

// A1 ようこそ。3枚の説明をめくり、最後にログインへ進む（docs/pages/onboarding.md）。
export function WelcomeSlides({ onFinish }: WelcomeSlidesProps) {
  const [index, setIndex] = useState(0);
  const slide = SLIDES[index];
  const isLast = index === SLIDES.length - 1;

  function next() {
    if (isLast) {
      onFinish();
      return;
    }
    setIndex((i) => i + 1);
  }

  return (
    <section
      aria-label="AirDropの説明"
      className="flex min-h-dvh w-full flex-col justify-between px-6 pt-16 pb-[max(32px,env(safe-area-inset-bottom))]"
    >
      <div className="flex flex-1 flex-col justify-center gap-4 text-center">
        <h1 className="m-0 text-3xl font-bold tracking-tight text-ink">
          {slide.title}
        </h1>
        <p className="m-0 text-base leading-7 text-ink-sub">{slide.body}</p>
      </div>

      <div className="flex flex-col items-center gap-6">
        <div
          className="flex gap-2"
          role="img"
          aria-label={`${SLIDES.length}枚中${index + 1}枚目`}
        >
          {SLIDES.map((s, i) => (
            <span
              key={s.title}
              aria-hidden="true"
              className={
                i === index
                  ? "h-2 w-6 rounded-full bg-primary"
                  : "h-2 w-2 rounded-full bg-handle"
              }
            />
          ))}
        </div>
        <Button className="w-full" onClick={next}>
          {isLast ? "はじめる" : "次へ"}
        </Button>
      </div>
    </section>
  );
}
