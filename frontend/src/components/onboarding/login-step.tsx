"use client";

import { useState } from "react";
import { Button } from "@/components/ui/button";
import { Notice } from "@/components/ui/notice";
import { signInWithDiscord } from "@/lib/supabase/auth";
import { OnboardingBody, OnboardingFrame } from "./onboarding-frame";

// A2 ログイン（docs/pages/onboarding.md）。ログイン方法は Discord だけで、利用者の制限はない。
// Discord の認証へ移動する。戻ってきたら、/ の判定から次の画面が決まる。
export function LoginStep() {
  const [pending, setPending] = useState(false);
  const [failed, setFailed] = useState(false);

  async function handleClick() {
    setPending(true);
    setFailed(false);
    try {
      const error = await signInWithDiscord();
      if (error) {
        setFailed(true);
        setPending(false);
      }
    } catch {
      setFailed(true);
      setPending(false);
    }
  }

  return (
    <OnboardingFrame
      footer={
        <Button
          variant="discord"
          className="w-full"
          disabled={pending}
          onClick={handleClick}
        >
          {pending ? "Discordへ移動しています" : "Discordでログイン"}
        </Button>
      }
    >
      <OnboardingBody
        title="ログインして始めます"
        lead="ログインには Discord のアカウントを使います。ログイン方法はこれだけで、利用できる人の制限はありません。"
      >
        {failed && (
          <Notice kind="error" title="ログインを始められませんでした">
            時間をおいて、もう一度お試しください。
          </Notice>
        )}
      </OnboardingBody>
    </OnboardingFrame>
  );
}
