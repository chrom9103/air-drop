"use client";

import { useEffect, useState } from "react";
import { Button } from "@/components/ui/button";
import { Notice } from "@/components/ui/notice";
import { useGeolocation } from "@/hooks/use-geolocation";
import { OnboardingBody, OnboardingFrame } from "./onboarding-frame";

type LocationStepProps = {
  // 位置が取れたら呼ぶ（A4 へ進む）。
  onReady: () => void;
};

const USES = [
  "近くのDropを拾えるかを確かめるため",
  "地図に自分の位置を出すため",
] as const;

// A3 位置情報の許可。使い道を説明してから、利用者の操作でブラウザの許可を出す（docs/pages/onboarding.md）。
// 失敗したら「もう一度試す」で、監視を作り直す。監視の状態は共有の store にあるので、
// 試し直しは中身ごと作り直す（key を変える）ことで行う。
export function LocationStep({ onReady }: LocationStepProps) {
  const [attempt, setAttempt] = useState(0);
  return (
    <LocationAttempt
      key={attempt}
      autoStart={attempt > 0}
      onReady={onReady}
      onRetry={() => setAttempt((a) => a + 1)}
    />
  );
}

function LocationAttempt({
  autoStart,
  onReady,
  onRetry,
}: LocationStepProps & { autoStart: boolean; onRetry: () => void }) {
  const [requested, setRequested] = useState(autoStart);
  const geo = useGeolocation(requested);

  useEffect(() => {
    if (geo.status === "ready") onReady();
  }, [geo.status, onReady]);

  const locating = requested && geo.status === "locating";
  const unavailable = geo.status === "unsupported";
  const failed = geo.status === "error";

  return (
    <OnboardingFrame
      footer={
        failed ? (
          <Button className="w-full" onClick={onRetry}>
            もう一度試す
          </Button>
        ) : (
          <Button
            className="w-full"
            disabled={locating || unavailable}
            onClick={() => setRequested(true)}
          >
            {locating ? "現在地を確認しています" : "現在地を許可する"}
          </Button>
        )
      }
    >
      <OnboardingBody
        title="現在地を使います"
        lead="AirDrop で現在地を使うのは、次の 2 つのためです。"
      >
        <ul className="m-0 flex list-none flex-col gap-3 p-0">
          {USES.map((use) => (
            <li
              key={use}
              className="flex items-start gap-3 text-[15px] leading-7 text-ink"
            >
              <span
                aria-hidden="true"
                className="mt-3 size-1.5 shrink-0 rounded-full bg-primary"
              />
              {use}
            </li>
          ))}
        </ul>
        <p className="m-0 text-[13px] leading-6 text-ink-sub">
          地図に出すDropの位置は、ぼかして表示します。「現在地を許可する」を押すと、ブラウザの許可の確認が出ます。
        </p>

        {unavailable && (
          <Notice kind="error" title="この画面では位置情報を使えません">
            HTTPSで開いているか、ブラウザが位置情報に対応しているかを確認してください。
          </Notice>
        )}
        {geo.status === "error" && geo.reason === "denied" && (
          <Notice kind="error" title="位置情報が許可されていません">
            ブラウザの設定で、このサイトの位置情報を許可してから、「もう一度試す」を押してください。
          </Notice>
        )}
        {geo.status === "error" && geo.reason !== "denied" && (
          <Notice kind="error" title="現在地を取得できませんでした">
            窓際か屋外に出て、「もう一度試す」を押してください。
          </Notice>
        )}
      </OnboardingBody>
    </OnboardingFrame>
  );
}
