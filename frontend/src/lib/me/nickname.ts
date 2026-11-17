// ニックネームの検査。前後の空白を除いて1〜20字（docs/api/v1/me.md）。
// 文字数は未決のため、設定値（仮）にする。他の人と同じ名前も使える。
export const NICKNAME_MIN_LENGTH = 1;
export const NICKNAME_MAX_LENGTH = 20;

export type NicknameCheck = { ok: true; value: string } | { ok: false };

// 文字数は絵文字などを1字として数える（[...s] でコードポイント単位にする）。
export function checkNickname(raw: string): NicknameCheck {
  const value = raw.trim();
  const length = [...value].length;
  if (length < NICKNAME_MIN_LENGTH || length > NICKNAME_MAX_LENGTH) {
    return { ok: false };
  }
  return { ok: true, value };
}
