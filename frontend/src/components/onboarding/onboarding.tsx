"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { readLocationPermission } from "@/lib/geolocation/permission";
import {
  type OnboardingScreen,
  firstOnboardingScreen,
} from "@/lib/onboarding/flow";
import { createLeaveToLogin } from "@/lib/onboarding/leave";
import { o2Tank } from "@/lib/me/tank";
import { postDraft } from "@/lib/post/draft";
import { signOutLocally } from "@/lib/supabase/auth";
import { createClient } from "@/lib/supabase/client";
import { MapScreen } from "@/components/map/map-screen";
import { GuidelinesStep } from "./guidelines-step";
import { LocationStep } from "./location-step";
import { LoginStep } from "./login-step";
import { WelcomeSlides } from "./welcome-slides";

type Screen = OnboardingScreen | "checking" | "login" | "map";

// 初回の画面（A1〜A4）を順番に出す。
// A4 の次は B1（地図）を出す。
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
  // API が 401 を返したときに呼ぶ。この端末のセッションを消し、ログインへ戻す
  // （消さないと、再読み込みでログイン済みと判定され、A4 との行き来が続く。lib/supabase/auth.ts）。
  // 消し終えるのは待たない。何度呼ばれても1回だけにする（lib/onboarding/leave.ts）。
  // 投稿の下書きと O2 タンクの状態も消す。同じ端末で別の人がログインしたときに、前の人のものを見せないため。
  const goToLogin = useMemo(
    () =>
      createLeaveToLogin(() => {
        postDraft.clear();
        o2Tank.clear();
        setScreen("login");
      }, signOutLocally),
    [],
  );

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

  // 投稿で 403 nickname_required・guidelines_required が返ったら A4 を出す（docs/pages/post.md）。
  // A4 が終わると地図に戻る。クエリはそのまま残るので、C1 のプレビューが開き直る。
  return (
    <MapScreen
      onLoginRequired={goToLogin}
      onOnboardingRequired={goToGuidelines}
    />
  );
}
