"use client";

import { useEffect, useState } from "react";
import { Button } from "@/components/ui/button";
import { Notice } from "@/components/ui/notice";
import { useGeolocation } from "@/hooks/use-geolocation";

type LocationStepProps = {
  // 位置が取れたら呼ぶ（A4 へ進む）。
  onReady: () => void;
};

// A3 位置情報の許可。使い道を説明してから、利用者の操作でブラウザの許可を出す（docs/pages/onboarding.md）。
export function LocationStep({ onReady }: LocationStepProps) {
  const [requested, setRequested] = useState(false);
  const geo = useGeolocation(requested);

  useEffect(() => {
    if (geo.status === "ready") onReady();
  }, [geo.status, onReady]);

  return (
    <section
      aria-labelledby="location-step-title"
      className="flex min-h-dvh w-full flex-col justify-center gap-6 px-6 py-16"
    >
      <div className="flex flex-col gap-3 text-center">
        <h1
          id="location-step-title"
          className="m-0 text-2xl font-bold tracking-tight text-ink"
        >
          現在地を使います
        </h1>
        <p className="m-0 text-base leading-7 text-ink-sub">
          近くのDropを拾えるかを確かめるため、現在地を使います。地図に出すDropの位置は、ぼかして表示します。
        </p>
      </div>

      {geo.status === "unsupported" && (
        <Notice kind="error" title="この画面では位置情報を使えません">
          HTTPSで開いているか、ブラウザが位置情報に対応しているかを確認してください。
        </Notice>
      )}

      {geo.status === "error" && geo.reason === "denied" && (
        <Notice kind="error" title="位置情報が許可されていません">
          ブラウザの設定で、このサイトの位置情報を許可してから、もう一度お試しください。
        </Notice>
      )}

      {geo.status === "error" && geo.reason !== "denied" && (
        <Notice kind="error" title="現在地を取得できませんでした">
          窓際か屋外に出て、もう一度お試しください。
        </Notice>
      )}

      <Button
        className="w-full"
        disabled={requested || geo.status === "unsupported"}
        onClick={() => setRequested(true)}
      >
        {requested && geo.status === "locating"
          ? "現在地を確認しています"
          : "現在地を許可する"}
      </Button>
    </section>
  );
}
