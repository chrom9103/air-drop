// A4（ガイドラインとニックネーム）の「はじめる」で送る通信（docs/pages/onboarding.md）。
// 未同意なら先に同意を送り、続けてニックネームを送る。
import { agreeToGuidelines, type MeResult, updateNickname } from "./api";

// agreed は、送り終えた時点でガイドラインに同意済みか。ニックネームで失敗しても、同意が通っていれば true。
// 画面はこれを覚え、ニックネームを直して送り直すときに同意を送り直さない。
export type OnboardingSubmit = {
  agreed: boolean;
  result: MeResult;
};

export async function submitOnboarding(
  alreadyAgreed: boolean,
  nickname: string,
): Promise<OnboardingSubmit> {
  if (!alreadyAgreed) {
    const a = await agreeToGuidelines();
    if (!a.ok) {
      return { agreed: false, result: a };
    }
  }
  return { agreed: true, result: await updateNickname(nickname) };
}
