"use client";

import { type FormEvent, useEffect, useState } from "react";
import { Button } from "@/components/ui/button";
import { Notice } from "@/components/ui/notice";
import { GUIDELINES_INTRO, GUIDELINES_SECTIONS } from "@/lib/guidelines";
import {
  checkNickname,
  NICKNAME_MAX_LENGTH,
  NICKNAME_MIN_LENGTH,
} from "@/lib/me/nickname";
import { agreeToGuidelines, getMe, updateNickname } from "@/lib/me/stub";
import { OnboardingBody, OnboardingFrame } from "./onboarding-frame";

type GuidelinesStepProps = {
  // 同意とニックネームが済んだら呼ぶ（B1 の地図へ進む）。
  onDone: () => void;
};

type Phase = "loading" | "form" | "error";

// A4 同意とニックネーム（docs/pages/onboarding.md）。
// 同意とニックネームを 1 つの画面にまとめ、「はじめる」は両方そろうまで押せない。
// 押せない理由は、ボタンの下に文で出す（visual-design.md 2.6）。
// 通信は API-01 のスタブ（lib/me/stub.ts）で行う。文面は lib/guidelines を参照する。
export function GuidelinesStep({ onDone }: GuidelinesStepProps) {
  const [phase, setPhase] = useState<Phase>("loading");
  const [alreadyAgreed, setAlreadyAgreed] = useState(false);
  const [agreed, setAgreed] = useState(false);
  const [nickname, setNickname] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [invalid, setInvalid] = useState(false);

  useEffect(() => {
    let active = true;
    async function load() {
      const r = await getMe();
      if (!active) return;
      if (!r.ok) {
        setPhase("error");
        return;
      }
      if (r.me.guidelines_agreed && r.me.nickname !== null) {
        onDone();
        return;
      }
      setAlreadyAgreed(r.me.guidelines_agreed);
      setAgreed(r.me.guidelines_agreed);
      setPhase("form");
    }
    void load();
    return () => {
      active = false;
    };
  }, [onDone]);

  const nicknameOk = checkNickname(nickname).ok;
  const ready = agreed && nicknameOk;
  const reason = !agreed
    ? "ガイドラインに同意すると押せます"
    : !nicknameOk
      ? `ニックネームを${NICKNAME_MIN_LENGTH}〜${NICKNAME_MAX_LENGTH}字で入力すると押せます`
      : undefined;

  async function save(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (!ready || submitting) return;
    setInvalid(false);
    setSubmitting(true);
    if (!alreadyAgreed) {
      const a = await agreeToGuidelines();
      if (!a.ok) {
        setSubmitting(false);
        setPhase("error");
        return;
      }
    }
    const r = await updateNickname(nickname);
    setSubmitting(false);
    if (r.ok) {
      onDone();
      return;
    }
    if (r.code === "invalid_request") {
      setInvalid(true);
      return;
    }
    setPhase("error");
  }

  if (phase === "loading") return null;

  if (phase === "error") {
    return (
      <OnboardingFrame>
        <OnboardingBody title="読み込めませんでした">
          <Notice kind="error" title="通信できませんでした">
            時間をおいて、もう一度お試しください。
          </Notice>
        </OnboardingBody>
      </OnboardingFrame>
    );
  }

  return (
    <form onSubmit={save} noValidate className="flex flex-1 flex-col">
      <OnboardingFrame
        footer={
          <Button
            type="submit"
            className="w-full"
            disabled={!ready || submitting}
            reason={reason}
          >
            はじめる
          </Button>
        }
      >
        <OnboardingBody
          title="ガイドラインとニックネーム"
          lead="はじめる前に、ガイドラインを読んで同意し、ニックネームを決めてください。ニックネームは、あとから設定で変えられます。"
        >
          <section
            aria-labelledby="guidelines-heading"
            className="flex flex-col gap-3"
          >
            <h2
              id="guidelines-heading"
              className="m-0 text-[15px] font-bold text-ink"
            >
              ガイドライン
            </h2>
            <div
              role="region"
              aria-labelledby="guidelines-heading"
              tabIndex={0}
              className="flex max-h-56 flex-col gap-4 overflow-y-auto rounded-xl border border-line bg-white p-4 text-[14px] leading-6 text-ink focus-visible:outline-2 focus-visible:outline-primary"
            >
              <p className="m-0 text-ink-sub">{GUIDELINES_INTRO}</p>
              {GUIDELINES_SECTIONS.map((section) => (
                <div key={section.heading} className="flex flex-col gap-1.5">
                  <h3 className="m-0 text-[14px] font-bold text-ink">
                    {section.heading}
                  </h3>
                  <ul className="m-0 flex list-disc flex-col gap-1.5 pl-5">
                    {section.items.map((item) => (
                      <li key={item}>{item}</li>
                    ))}
                  </ul>
                </div>
              ))}
            </div>
            <label className="flex min-h-11 cursor-pointer items-center gap-3 text-[15px] text-ink">
              <input
                type="checkbox"
                name="agree"
                checked={agreed}
                disabled={alreadyAgreed}
                onChange={(e) => setAgreed(e.target.checked)}
                className="size-5 accent-primary"
              />
              ガイドラインを読み、同意します
            </label>
          </section>

          <section className="flex flex-col gap-3">
            <label
              htmlFor="nickname"
              className="text-[15px] font-bold text-ink"
            >
              ニックネーム
            </label>
            <input
              id="nickname"
              name="nickname"
              value={nickname}
              onChange={(e) => setNickname(e.target.value)}
              maxLength={NICKNAME_MAX_LENGTH * 2}
              autoComplete="nickname"
              aria-invalid={invalid}
              aria-describedby="nickname-hint"
              className="h-12 rounded-xl border border-line bg-white px-3.5 text-[16px] text-ink outline-none focus-visible:outline-2 focus-visible:outline-primary"
            />
            <p
              id="nickname-hint"
              className="m-0 text-[13px] leading-6 text-ink-sub"
            >
              {NICKNAME_MIN_LENGTH}〜{NICKNAME_MAX_LENGTH}
              字（前後の空白は除きます）。他の人と同じ名前も使えます。Dropごとに、ハンドルネームを付けることもできます。
            </p>
            {invalid && (
              <Notice kind="error" title="ニックネームの字数を確認してください">
                {NICKNAME_MIN_LENGTH}〜{NICKNAME_MAX_LENGTH}
                字で入力してください。
              </Notice>
            )}
          </section>
        </OnboardingBody>
      </OnboardingFrame>
    </form>
  );
}
