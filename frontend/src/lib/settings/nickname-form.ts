// D3 の「ニックネームを変える」の欄の検査と、保存に失敗したときの扱い（デザインキャンバス「D3 の状態とエラー」）。
// 字数の決まりは A4 と同じ（lib/me/nickname.ts）。
import {
  checkNickname,
  NICKNAME_MAX_LENGTH,
  NICKNAME_MIN_LENGTH,
} from "../me/nickname";

// 欄の右に出す字数。前後の空白を除き、絵文字などを 1 字として数える（checkNickname と同じ数え方）。
export function nicknameLength(raw: string): number {
  return [...raw.trim()].length;
}

export type NicknameField =
  { ok: true; value: string } | { ok: false; message: string };

// 送る前に止める。止めたときは、欄の下に出す文言を返す。
export function checkNicknameField(raw: string): NicknameField {
  const checked = checkNickname(raw);
  if (checked.ok) return checked;
  const length = nicknameLength(raw);
  if (length < NICKNAME_MIN_LENGTH) {
    return { ok: false, message: "ニックネームを入れてください" };
  }
  if (length > NICKNAME_MAX_LENGTH) {
    return {
      ok: false,
      message: `${length - NICKNAME_MAX_LENGTH}字多いです。${NICKNAME_MAX_LENGTH}字以内にしてください`,
    };
  }
  // 字数は範囲内でも、使えない文字（U+0000）が入っている。
  return { ok: false, message: "使えない文字が入っています" };
}

// 保存（PATCH /v1/me）に失敗したときの扱い。
// login：401。ログインへ戻す。onboarding：403 guidelines_required。A4 を出す（D3 からはふつう起きない）。
// field：400 invalid_request。欄を赤くする（ふつうは送る前に止まる）。
// retry：通信の失敗・429・500 など。欄の下に出し、入力は残す。
export type NicknameSaveFailure =
  | { kind: "login" }
  | { kind: "onboarding" }
  | { kind: "field"; message: string }
  | { kind: "retry"; message: string };

export function nicknameSaveFailure(
  code: string | undefined,
): NicknameSaveFailure {
  switch (code) {
    case "unauthorized":
      return { kind: "login" };
    case "guidelines_required":
      return { kind: "onboarding" };
    case "invalid_request":
      return {
        kind: "field",
        message: `${NICKNAME_MIN_LENGTH}〜${NICKNAME_MAX_LENGTH}字にしてください`,
      };
    default:
      return {
        kind: "retry",
        message: "保存できませんでした。少し待ってから試してください",
      };
  }
}
