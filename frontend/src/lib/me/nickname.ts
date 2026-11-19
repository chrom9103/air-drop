// ニックネームの検査。前後の空白を除いて1〜16字（docs/api/v1/me.md）。他の人と同じ名前も使える。
// 上限は profiles の check（1〜16字）と揃える。
export const NICKNAME_MIN_LENGTH = 1;
export const NICKNAME_MAX_LENGTH = 16;

export type NicknameCheck = { ok: true; value: string } | { ok: false };

// 文字数は絵文字などを1字として数える（[...s] でコードポイント単位にする）。
// U+0000 を含むものも受け付けない。サーバー（backend/internal/me の normalizeNickname）と揃える。
export function checkNickname(raw: string): NicknameCheck {
  const value = raw.trim();
  const length = [...value].length;
  if (
    value.includes("\u0000") ||
    length < NICKNAME_MIN_LENGTH ||
    length > NICKNAME_MAX_LENGTH
  ) {
    return { ok: false };
  }
  return { ok: true, value };
}
