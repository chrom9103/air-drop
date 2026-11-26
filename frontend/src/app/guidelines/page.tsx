import type { Metadata } from "next";
import Link from "next/link";
import { GuidelinesContent } from "@/components/guidelines/guidelines-content";
import {
  OnboardingBody,
  OnboardingFrame,
} from "@/components/onboarding/onboarding-frame";
import { buttonClassName } from "@/components/ui/class-names";

export const metadata: Metadata = {
  title: "ガイドライン | AirDrop",
  description: "AirDrop を安心して使うためのガイドラインです。",
};

// ガイドラインのページ（docs/pages/guidelines/index.md）。
// ログインしていなくても読めて、リンクで共有できる。通信をしないので、静的に書き出す。
// 文面は A4 と共通の GuidelinesContent（lib/guidelines）で出す。
// 見た目は A4 と同じ枠を使い、本文は枠に閉じ込めずページ全体でスクロールする。
export default function GuidelinesPage() {
  return (
    <main>
      <OnboardingFrame
        footer={
          <Link href="/" className={buttonClassName("primary", "w-full")}>
            AirDrop を開く
          </Link>
        }
      >
        <OnboardingBody title="ガイドライン">
          <div className="flex flex-col gap-5 text-[15px] leading-7 text-ink">
            <GuidelinesContent headingLevel="h2" />
          </div>
        </OnboardingBody>
      </OnboardingFrame>
    </main>
  );
}
