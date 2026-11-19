// A4（ガイドラインとニックネーム）の通信の順番と、結果に対する画面の扱い（docs/pages/onboarding.md）。
import { getErrorMessage } from "../api/error-messages";
import { agreeToGuidelines, type MeResult, updateNickname } from "./api";

// agreed は、送り終えた時点でガイドラインに同意済みか。ニックネームで失敗しても、同意が通っていれば true。
// 画面はこれを覚え、ニックネームを直して送り直すときに同意を送り直さない。
export type OnboardingSubmit = {
  agreed: boolean;
  result: MeResult;
};

// 「はじめる」で送る。未同意なら先に同意を送り、通ったらニックネームを送る。
// 通信の関数は例外を投げない（lib/me/api.ts）ので、同意が通ったことは必ず agreed に残る。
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

// 通信が失敗したときの画面の扱い。
// 401 unauthorized はログイン画面（A2）へ戻す（docs/api/README.md §5）。
// それ以外は、code に対応する固定文言を出す（lib/api/error-messages.ts。code が分からなければ既定の文言）。
// 400 invalid_request も字数の誤りとしては出さない。字数はフロントで確かめてから送る（範囲外なら「はじめる」を
// 押せない）ので、サーバーの 400 は字数の誤りとは限らないため。
export type OnboardingFailure =
  { kind: "login" } | { kind: "error"; message: string };

export function onboardingFailure(code: string | undefined): OnboardingFailure {
  if (code === "unauthorized") {
    return { kind: "login" };
  }
  return { kind: "error", message: getErrorMessage(code) };
}

// 送信の失敗が、ニックネームを断られたもの（PATCH /v1/me の 400 invalid_request）か。
// 画面は、ニックネームの欄を誤りとして示す（aria-invalid と、欄のそばのエラー）。
// 同意（ボディがない）の失敗は、ニックネームの誤りではないので含めない。
export function nicknameRejected(saved: OnboardingSubmit): boolean {
  return (
    saved.agreed && !saved.result.ok && saved.result.code === "invalid_request"
  );
}
