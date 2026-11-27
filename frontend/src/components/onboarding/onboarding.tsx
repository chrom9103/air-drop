"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { readLocationPermission } from "@/lib/geolocation/permission";
import {
  type OnboardingScreen,
  firstOnboardingScreen,
} from "@/lib/onboarding/flow";
import { createLeaveToLogin } from "@/lib/onboarding/leave";
import { SETTINGS_NOTICE_MS } from "@/lib/settings/config";
import { useTimedMessage } from "@/hooks/use-timed-message";
import { o2Tank } from "@/lib/me/tank";
import { postDraft } from "@/lib/post/draft";
import { signOutLocally } from "@/lib/supabase/auth";
import { createClient } from "@/lib/supabase/client";
import { MapScreen } from "@/components/map/map-screen";
import { Toast } from "@/components/ui/toast";
import { GuidelinesStep } from "./guidelines-step";
import { LocationStep } from "./location-step";
import { LoginStep } from "./login-step";
import { WelcomeSlides } from "./welcome-slides";

type Screen = OnboardingScreen | "checking" | "login" | "map";

// 初回の画面（A1〜A4）を順番に出す。
// A4 の次は B1（地図）を出す。
// 判定に失敗したら未ログインとして A1 から始める。
// 設定（D3）でログアウトしたら A2、アカウントを削除したら A1 に戻し、戻った先に知らせを出す。
export function Onboarding() {
  const [screen, setScreen] = useState<Screen>("checking");
  const [notice, showNotice] = useTimedMessage(SETTINGS_NOTICE_MS);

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

  // 設定（D3）から離れる。この端末のセッションを消し（終わるのは待たない。lib/supabase/auth.ts）、
  // 投稿の下書きと O2 タンクの状態も消す（401 のときと同じく、同じ端末で次にログインした人に見せないため）。
  // ログアウトはこの端末だけ（scope: local）にする。アカウントを削除したときは、サーバーで利用者が消えている。
  function leaveFromSettings(to: "login" | "slides", message: string) {
    postDraft.clear();
    o2Tank.clear();
    void signOutLocally();
    setScreen(to);
    showNotice(message);
  }

  return (
    <>
      {content()}
      <Toast message={notice} />
    </>
  );

  // いまの画面。知らせ（Toast）は画面が変わっても残すので、画面の外に置く。
  function content() {
    switch (screen) {
      case "checking":
        return null;
      case "slides":
        return <WelcomeSlides onFinish={() => setScreen("login")} />;
      case "login":
        return <LoginStep />;
      case "location":
        return <LocationStep onReady={goToGuidelines} />;
      case "guidelines":
        return <GuidelinesStep onDone={goToMap} onLoginRequired={goToLogin} />;
      case "map":
        // 投稿で 403 nickname_required・guidelines_required が返ったら A4 を出す（docs/pages/post.md）。
        // A4 が終わると地図に戻る。クエリはそのまま残るので、C1 のプレビューが開き直る。
        return (
          <MapScreen
            onLoginRequired={goToLogin}
            onOnboardingRequired={goToGuidelines}
            onSignOut={() => leaveFromSettings("login", "ログアウトしました")}
            onAccountDeleted={() =>
              leaveFromSettings("slides", "アカウントを削除しました")
            }
          />
        );
    }
  }
}
