"use client";

import { type FormEvent, useCallback, useEffect, useState } from "react";
import { Button } from "@/components/ui/button";
import { Notice } from "@/components/ui/notice";
import { GUIDELINES_INTRO, GUIDELINES_SECTIONS } from "@/lib/guidelines";
import {
  checkNickname,
  NICKNAME_MAX_LENGTH,
  NICKNAME_MIN_LENGTH,
} from "@/lib/me/nickname";
import { fetchMe } from "@/lib/me/api";
import {
  nicknameRejected,
  onboardingFailure,
  submitOnboarding,
} from "@/lib/me/onboarding";
import { OnboardingBody, OnboardingFrame } from "./onboarding-frame";

type GuidelinesStepProps = {
  // 同意とニックネームが済んだら呼ぶ（B1 の地図へ進む）。
  onDone: () => void;
  // 401 unauthorized が返ったら呼ぶ（A2 のログインへ戻す。docs/api/README.md §5）。
  onLoginRequired: () => void;
};

type Phase = "loading" | "form" | "error";

// A4 同意とニックネーム（docs/pages/onboarding.md）。
// 同意とニックネームを 1 つの画面にまとめ、「はじめる」は両方そろうまで押せない。
// 押せない理由は、ボタンの下に文で出す（visual-design.md 2.6）。
// 通信は API-01（lib/me/api.ts、送る順と失敗の扱いは lib/me/onboarding.ts）で行う。文面は lib/guidelines を参照する。
// 読み込みの失敗はエラーの画面に出し、「もう一度試す」で読み込み直せるようにする（429 や通信の失敗は、待てば通るため）。
// 送信の失敗はフォームを残したままボタンの上に出し、送り直せるようにする。ニックネームを断られたとき
// （400 invalid_request）は、ボタンの上ではなくニックネームの欄のそばに出し、欄を誤りとして示す（aria-invalid）。
// 入力を変えたら、送信の失敗の表示は消す（直した後も誤りに見えないように）。
// 401 のときはログインへ戻す。戻り終えるまで「はじめる」を押せないままにし、同じトークンで送り直さない。
export function GuidelinesStep({
  onDone,
  onLoginRequired,
}: GuidelinesStepProps) {
  const [phase, setPhase] = useState<Phase>("loading");
  const [errorMessage, setErrorMessage] = useState("");
  const [alreadyAgreed, setAlreadyAgreed] = useState(false);
  const [agreed, setAgreed] = useState(false);
  const [nickname, setNickname] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [submitError, setSubmitError] = useState("");
  const [nicknameInvalid, setNicknameInvalid] = useState(false);
  // 読み込み直すたびに増やす。useEffect がこれを見て、もう一度 GET /v1/me を送る。
  const [loadCount, setLoadCount] = useState(0);

  // 読み込みの失敗を画面に出す（401 はログインへ戻す）。
  const failLoading = useCallback(
    (code: string | undefined) => {
      const f = onboardingFailure(code);
      if (f.kind === "login") {
        onLoginRequired();
        return;
      }
      setErrorMessage(f.message);
      setPhase("error");
    },
    [onLoginRequired],
  );

  useEffect(() => {
    let active = true;
    async function load() {
      const r = await fetchMe();
      if (!active) return;
      if (!r.ok) {
        failLoading(r.code);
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
  }, [onDone, failLoading, loadCount]);

  function reload() {
    setPhase("loading");
    setLoadCount((n) => n + 1);
  }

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
    clearSubmitError();
    setSubmitting(true);
    const saved = await submitOnboarding(alreadyAgreed, nickname);
    // ニックネームで失敗しても、送り直すときに同意を送り直さない
    if (saved.agreed) setAlreadyAgreed(true);
    if (saved.result.ok) {
      onDone();
      return;
    }
    const f = onboardingFailure(saved.result.code);
    if (f.kind === "login") {
      // submitting は戻さない。ログインへ戻り終えるまで、送り直させない
      onLoginRequired();
      return;
    }
    setSubmitting(false);
    setSubmitError(f.message);
    setNicknameInvalid(nicknameRejected(saved));
  }

  function clearSubmitError() {
    setSubmitError("");
    setNicknameInvalid(false);
  }

  if (phase === "loading") return null;

  if (phase === "error") {
    return (
      <OnboardingFrame>
        <OnboardingBody title="読み込めませんでした">
          <Notice kind="error" title={errorMessage} />
          <Button type="button" className="w-full" onClick={reload}>
            もう一度試す
          </Button>
        </OnboardingBody>
      </OnboardingFrame>
    );
  }

  return (
    <form onSubmit={save} noValidate className="flex flex-1 flex-col">
      <OnboardingFrame
        footer={
          <div className="flex flex-col gap-3">
            {submitError && !nicknameInvalid && (
              <Notice kind="error" title={submitError} />
            )}
            <Button
              type="submit"
              className="w-full"
              disabled={!ready || submitting}
              reason={reason}
            >
              はじめる
            </Button>
          </div>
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
                onChange={(e) => {
                  setAgreed(e.target.checked);
                  clearSubmitError();
                }}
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
              onChange={(e) => {
                setNickname(e.target.value);
                clearSubmitError();
              }}
              maxLength={NICKNAME_MAX_LENGTH * 2}
              autoComplete="nickname"
              aria-invalid={nicknameInvalid}
              aria-describedby={
                nicknameInvalid
                  ? "nickname-hint nickname-error"
                  : "nickname-hint"
              }
              className="h-12 rounded-xl border border-line bg-white px-3.5 text-[16px] text-ink outline-none focus-visible:outline-2 focus-visible:outline-primary"
            />
            <p
              id="nickname-hint"
              className="m-0 text-[13px] leading-6 text-ink-sub"
            >
              {NICKNAME_MIN_LENGTH}〜{NICKNAME_MAX_LENGTH}
              字（前後の空白は除きます）。他の人と同じ名前も使えます。Dropごとに、ハンドルネームを付けることもできます。
            </p>
            {nicknameInvalid && (
              <div id="nickname-error">
                <Notice kind="error" title={submitError}>
                  ニックネームを確かめて、もう一度お試しください。
                </Notice>
              </div>
            )}
          </section>
        </OnboardingBody>
      </OnboardingFrame>
    </form>
  );
}
