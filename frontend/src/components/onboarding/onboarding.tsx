"use client";

import { useCallback, useEffect, useState } from "react";
import { LoginButton } from "@/app/login-button";
import { readLocationPermission } from "@/lib/geolocation/permission";
import {
  type OnboardingScreen,
  firstOnboardingScreen,
} from "@/lib/onboarding/flow";
import { createClient } from "@/lib/supabase/client";
import { GuidelinesStep } from "./guidelines-step";
import { LocationStep } from "./location-step";
import { WelcomeSlides } from "./welcome-slides";

type Screen = OnboardingScreen | "checking" | "login" | "map";

// 初回の画面（A1〜A4）を順番に出す。
// B1（地図）はまだ作らないので、A4 の次は仮の表示にする。
// 判定に失敗したら未ログインとして A1 から始める。
export function Onboarding() {
  const [screen, setScreen] = useState<Screen>("checking");

  useEffect(() => {
    let active = true;
    async function decide() {
      let signedIn = false;
      try {
        const { data } = await createClient().auth.getClaims();
        signedIn = data !== null;
      } catch {
        // 確認できなければ未ログインとして扱う
      }
      const locationPermission = signedIn
        ? await readLocationPermission()
        : "unknown";
      if (active) {
        setScreen(firstOnboardingScreen({ signedIn, locationPermission }));
      }
    }
    void decide();
    return () => {
      active = false;
    };
  }, []);

  const goToMap = useCallback(() => setScreen("map"), []);
  const goToGuidelines = useCallback(() => setScreen("guidelines"), []);

  if (screen === "checking") return null;

  if (screen === "slides") {
    return <WelcomeSlides onFinish={() => setScreen("login")} />;
  }

  if (screen === "login") {
    return (
      <section className="flex min-h-dvh w-full flex-col items-center justify-center gap-6 px-6 py-16 text-center">
        <h1 className="m-0 text-2xl font-bold tracking-tight text-ink">
          Discordでログイン
        </h1>
        <LoginButton />
      </section>
    );
  }

  if (screen === "location") {
    return <LocationStep onReady={goToGuidelines} />;
  }

  if (screen === "guidelines") {
    return <GuidelinesStep onDone={goToMap} />;
  }

  // B1 の地図は未実装。
  return (
    <section className="flex min-h-dvh w-full items-center justify-center px-6 text-center">
      <p className="m-0 text-sm text-ink-sub">準備中です</p>
    </section>
  );
}
