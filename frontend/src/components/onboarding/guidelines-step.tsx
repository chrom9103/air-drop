"use client";

import { type FormEvent, useCallback, useEffect, useState } from "react";
import { Button } from "@/components/ui/button";
import { Notice } from "@/components/ui/notice";
import { PROVISIONAL_GUIDELINES } from "@/lib/guidelines/provisional";
import {
  checkNickname,
  NICKNAME_MAX_LENGTH,
  NICKNAME_MIN_LENGTH,
} from "@/lib/me/nickname";
import { fetchMe } from "@/lib/me/api";
import { getErrorMessage } from "@/lib/api/error-messages";
import {
  onboardingFailure,
  onboardingSubmitOutcome,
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
// 通信は API-01（lib/me/api.ts、送る順は lib/me/onboarding.ts）で行う。文面は仮（lib/guidelines/provisional.ts）。
// 通信の失敗は onboardingFailure で扱いを決める（401 はログインへ、ほかは code の文言を出す）。
// 読み込みの失敗はエラーの画面に出し、「もう一度試す」で読み込み直せるようにする（429 や通信の失敗は、待てば通るため）。
// 送信の失敗はフォームを残したままボタンの上に出す（送り直せるように）。
// 例外（ApiClientError 以外の失敗）も、読み込み中や送信中のまま止めず、失敗として出す。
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
  // loadCount は、読み込み直すたびに増やす。useEffect がこれを見て、もう一度 GET /v1/me を送る。
  const [loadCount, setLoadCount] = useState(0);

  // fail は、読み込みの失敗を画面に出す。code が分からない失敗（例外）は undefined。
  const fail = useCallback(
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
      let r: Awaited<ReturnType<typeof fetchMe>>;
      try {
        r = await fetchMe();
      } catch {
        if (active) fail(undefined);
        return;
      }
      if (!active) return;
      if (!r.ok) {
        fail(r.code);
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
  }, [onDone, fail, loadCount]);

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

  // 送信の失敗は、読み込みの失敗（phase = "error"）と分ける。
  // フォームと入力を残したままエラーを出し、もう一度「はじめる」を押せるようにする。
  async function save(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    if (!ready || submitting) return;
    setSubmitError("");
    setSubmitting(true);
    let saved: Awaited<ReturnType<typeof submitOnboarding>>;
    try {
      saved = await submitOnboarding(alreadyAgreed, nickname);
    } catch {
      setSubmitError(getErrorMessage(undefined));
      return;
    } finally {
      setSubmitting(false);
    }
    // ニックネームで失敗しても、送り直すときに同意を送り直さない
    if (saved.agreed) setAlreadyAgreed(true);
    const outcome = onboardingSubmitOutcome(saved);
    switch (outcome.kind) {
      case "done":
        onDone();
        return;
      case "login":
        onLoginRequired();
        return;
      case "error":
        setSubmitError(outcome.message);
        return;
    }
  }

  if (phase === "loading") return null;

  if (phase === "error") {
    return (
      <OnboardingFrame
        footer={
          <Button className="w-full" onClick={reload}>
            もう一度試す
          </Button>
        }
      >
        <OnboardingBody title="読み込めませんでした">
          <Notice kind="error" title={errorMessage} />
        </OnboardingBody>
      </OnboardingFrame>
    );
  }

  return (
    <form onSubmit={save} noValidate className="flex flex-1 flex-col">
      <OnboardingFrame
        footer={
          <div className="flex flex-col gap-3">
            {submitError && (
              <Notice kind="error" title="保存できませんでした">
                {submitError}
              </Notice>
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
              className="max-h-56 overflow-y-auto rounded-xl border border-line bg-white p-4 focus-visible:outline-2 focus-visible:outline-primary"
            >
              <ul className="m-0 flex list-disc flex-col gap-3 pl-5 text-[15px] leading-7 text-ink">
                {PROVISIONAL_GUIDELINES.map((line) => (
                  <li key={line}>{line}</li>
                ))}
              </ul>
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
          </section>
        </OnboardingBody>
      </OnboardingFrame>
    </form>
  );
}
