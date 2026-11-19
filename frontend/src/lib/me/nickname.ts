// ニックネームの検査。前後の空白を除いて1〜16字。他の人と同じ名前も使える。
// 文字数は未決（docs/api/v1/me.md は「1〜20字」）のため、設定値（仮）にする。
// 上限はサーバー（backend/internal/me の NicknameMaxRunes）と profiles の check（1〜16字）に合わせている。
export const NICKNAME_MIN_LENGTH = 1;
export const NICKNAME_MAX_LENGTH = 16;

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
