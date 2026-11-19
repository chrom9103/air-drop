"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { readLocationPermission } from "@/lib/geolocation/permission";
import {
  type OnboardingScreen,
  firstOnboardingScreen,
} from "@/lib/onboarding/flow";
import { signOutLocally } from "@/lib/supabase/auth";
import { createClient } from "@/lib/supabase/client";
import { GuidelinesStep } from "./guidelines-step";
import { LocationStep } from "./location-step";
import { LoginStep } from "./login-step";
import { OnboardingBody, OnboardingFrame } from "./onboarding-frame";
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
  // API が 401 を返したときに呼ぶ。この端末のセッションを消してからログインへ戻す
  // （消さないと、再読み込みでログイン済みと判定され、A4 との行き来が続く。lib/supabase/auth.ts）。
  // 消し終えるまでに何度呼ばれても、消すのとログインへ戻すのは1回だけにする。
  const leavingRef = useRef(false);
  const goToLogin = useCallback(() => {
    if (leavingRef.current) return;
    leavingRef.current = true;
    void signOutLocally().then(() => {
      leavingRef.current = false;
      setScreen("login");
    });
  }, []);

  if (screen === "checking") return null;

  if (screen === "slides") {
    return <WelcomeSlides onFinish={() => setScreen("login")} />;
  }

  if (screen === "login") {
    return <LoginStep />;
  }

  if (screen === "location") {
    return <LocationStep onReady={goToGuidelines} />;
  }

  if (screen === "guidelines") {
    return <GuidelinesStep onDone={goToMap} onLoginRequired={goToLogin} />;
  }

  // B1 の地図は未実装。
  return (
    <OnboardingFrame>
      <OnboardingBody title="準備中です" />
    </OnboardingFrame>
  );
}
