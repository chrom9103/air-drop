// A4（ガイドラインとニックネーム）の「はじめる」で送る通信（docs/pages/onboarding.md）。
// 未同意なら先に同意を送り、続けてニックネームを送る。
import { getErrorMessage } from "../api/error-messages";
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

// A4 の通信が失敗したときの画面の扱い。
// 401 unauthorized はログイン画面（A2）へ戻す（docs/api/README.md §5）。
// それ以外は、code に対応する固定文言を出す（lib/api/error-messages.ts）。
// 例外（code が分からない失敗）は code を undefined で渡し、既定の文言にする。
export type OnboardingFailure =
  { kind: "login" } | { kind: "error"; message: string };

export function onboardingFailure(code: string | undefined): OnboardingFailure {
  if (code === "unauthorized") {
    return { kind: "login" };
  }
  return { kind: "error", message: getErrorMessage(code) };
}

// 「はじめる」の結果に対する画面の扱い。
// done は B1 へ進む。invalid はニックネームの字数の誤りを出す（400 invalid_request）。
// login・error は onboardingFailure と同じ。error のときも、画面はフォームを残して送り直せるようにする
// （通信の失敗や 429 で、入力したニックネームを失わないため）。
export type OnboardingSubmitOutcome =
  { kind: "done" } | { kind: "invalid" } | OnboardingFailure;

export function onboardingSubmitOutcome(
  saved: OnboardingSubmit,
): OnboardingSubmitOutcome {
  if (saved.result.ok) {
    return { kind: "done" };
  }
  if (saved.result.code === "invalid_request") {
    return { kind: "invalid" };
  }
  return onboardingFailure(saved.result.code);
}
