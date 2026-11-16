"use client";

import { type FormEvent, useEffect, useState } from "react";
import { Button } from "@/components/ui/button";
import { Notice } from "@/components/ui/notice";
import { agreeToGuidelines, getMe, updateNickname } from "@/lib/me/stub";
import { NICKNAME_MAX_LENGTH, NICKNAME_MIN_LENGTH } from "@/lib/me/nickname";
import { PROVISIONAL_GUIDELINES } from "@/lib/guidelines/provisional";

type GuidelinesStepProps = {
  // 同意とニックネームが済んだら呼ぶ（B1 の地図へ進む）。
  onDone: () => void;
};

type Phase = "loading" | "read" | "nickname" | "error";

// A4 同意とニックネーム（docs/pages/onboarding.md）。
// 同意 → ニックネーム の順。どちらも済んでいれば、すぐ onDone を呼ぶ。
// 通信は API-01 のスタブ（lib/me/stub.ts）で行う。文面は仮（lib/guidelines/provisional.ts）。
export function GuidelinesStep({ onDone }: GuidelinesStepProps) {
  const [phase, setPhase] = useState<Phase>("loading");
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
      setPhase(r.me.guidelines_agreed ? "nickname" : "read");
    }
    void load();
    return () => {
      active = false;
    };
  }, [onDone]);

  async function agree() {
    setSubmitting(true);
    const r = await agreeToGuidelines();
    setSubmitting(false);
    if (r.ok) {
      setPhase("nickname");
    } else {
      setPhase("error");
    }
  }

  async function save(e: FormEvent<HTMLFormElement>) {
    e.preventDefault();
    setInvalid(false);
    setSubmitting(true);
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
      <section className="flex min-h-dvh w-full items-center justify-center px-6">
        <Notice kind="error" title="読み込めませんでした">
          時間をおいて、もう一度お試しください。
        </Notice>
      </section>
    );
  }

  if (phase === "read") {
    return (
      <section
        aria-labelledby="guidelines-title"
        className="flex min-h-dvh w-full flex-col justify-center gap-6 px-6 py-16"
      >
        <h1
          id="guidelines-title"
          className="m-0 text-2xl font-bold tracking-tight text-ink"
        >
          ガイドライン
        </h1>
        <ul className="m-0 flex list-disc flex-col gap-3 pl-5 text-[15px] leading-7 text-ink">
          {PROVISIONAL_GUIDELINES.map((line) => (
            <li key={line}>{line}</li>
          ))}
        </ul>
        <Button className="w-full" disabled={submitting} onClick={agree}>
          同意する
        </Button>
      </section>
    );
  }

  return (
    <section
      aria-labelledby="nickname-title"
      className="flex min-h-dvh w-full flex-col justify-center gap-6 px-6 py-16"
    >
      <div className="flex flex-col gap-3">
        <h1
          id="nickname-title"
          className="m-0 text-2xl font-bold tracking-tight text-ink"
        >
          ニックネーム
        </h1>
        <p className="m-0 text-[15px] leading-7 text-ink-sub">
          ニックネームは、あとから設定画面で変更できます。Dropごとにハンドルネームを付けることもできます。
        </p>
      </div>
      <form className="flex flex-col gap-4" onSubmit={save} noValidate>
        <label className="flex flex-col gap-2 text-sm font-bold text-ink">
          ニックネーム
          <input
            name="nickname"
            value={nickname}
            onChange={(e) => setNickname(e.target.value)}
            maxLength={NICKNAME_MAX_LENGTH * 2}
            autoComplete="nickname"
            aria-invalid={invalid}
            aria-describedby="nickname-hint"
            className="h-12 rounded-xl border border-line bg-white px-3.5 text-[15px] font-normal text-ink outline-none focus-visible:outline-2 focus-visible:outline-primary"
          />
        </label>
        <p id="nickname-hint" className="m-0 text-[13px] text-ink-sub">
          {NICKNAME_MIN_LENGTH}〜{NICKNAME_MAX_LENGTH}字（前後の空白は除きます）
        </p>
        {invalid && (
          <Notice kind="error" title="ニックネームの字数を確認してください">
            {NICKNAME_MIN_LENGTH}〜{NICKNAME_MAX_LENGTH}字で入力してください。
          </Notice>
        )}
        <Button type="submit" className="w-full" disabled={submitting}>
          決める
        </Button>
      </form>
    </section>
  );
}
