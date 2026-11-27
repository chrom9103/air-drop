// D3 のアカウント削除の確かめと、DELETE /v1/me の結果の扱い（デザインキャンバス「アカウント削除の確かめ」）。
import type { DeleteAccountResult } from "../me/api";

// ニックネームがまだない人（A4 の前）に入力してもらう言葉。
// 地図は A4 の後にしか出ないので、D3 でニックネームがないことはふつうない。
export const DELETE_CONFIRM_FALLBACK_WORD = "削除";

// 確かめのために入力してもらう言葉。いまのニックネーム（なければ「削除」）。
export function deleteConfirmWord(nickname: string | null): string {
  return nickname ?? DELETE_CONFIRM_FALLBACK_WORD;
}

// 前後の空白を除いて、確かめの言葉と同じなら押せる。
export function deleteConfirmed(
  input: string,
  nickname: string | null,
): boolean {
  return input.trim() === deleteConfirmWord(nickname);
}

// deleted：204 と 404 not_found（別の端末から先に消したときなど）。どちらも消えたものとして、A1 へ戻す。
// login：401。ログインへ戻す。
// retry：通信の失敗・429・500 など。モーダルの中に出す。
export type DeleteOutcome =
  { kind: "deleted" } | { kind: "login" } | { kind: "retry"; message: string };

export function deleteOutcome(result: DeleteAccountResult): DeleteOutcome {
  if (result.ok || result.code === "not_found") return { kind: "deleted" };
  if (result.code === "unauthorized") return { kind: "login" };
  return {
    kind: "retry",
    message: "削除できませんでした。少し待ってから試してください",
  };
}
