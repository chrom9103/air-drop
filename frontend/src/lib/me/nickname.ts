// ニックネームの検査。前後の空白を除いて1〜16字。他の人と同じ名前も使える。
// 文字数は未決（docs/api/v1/me.md は「1〜20字」）のため、設定値（仮）にする。
// 上限はサーバー（backend/internal/me の NicknameMaxRunes）と profiles の check（1〜16字）に合わせている。
export const NICKNAME_MIN_LENGTH = 1;
export const NICKNAME_MAX_LENGTH = 16;

export type NicknameCheck = { ok: true; value: string } | { ok: false };

// 文字数は絵文字などを1字として数える（[...s] でコードポイント単位にする）。
// U+0000 を含むものは受け付けない。サーバー（backend/internal/me の normalizeNickname）も、
// DB に保存できないため 400 で断る。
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
