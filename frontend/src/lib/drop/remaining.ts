// Drop の残り寿命の表示（B4、FE-09）。React に依存しないので、node のテストで確かめる。
// 時刻は端末の時計を使う。

const MINUTE_MS = 60 * 1000;
const HOUR_MS = 60 * MINUTE_MS;
const DAY_MS = 24 * HOUR_MS;

// 残り寿命の文言（案）。期限を過ぎていれば null（「空気に溶けました」に切り替える）。
// - 1 日以上：「残り 2日 5時間」（時間が 0 なら「残り 2日」）
// - 1 時間以上：「残り 5時間 12分」（分が 0 なら「残り 5時間」）
// - 1 分以上：「残り 12分」
// - 1 分未満：「まもなく溶けます」
// 端数は切り捨てる（残りを長く見せないため）。
export function remainingLabel(expiresAt: number, now: number): string | null {
  const remaining = expiresAt - now;
  if (remaining <= 0) return null;
  if (remaining < MINUTE_MS) return "まもなく溶けます";
  const days = Math.floor(remaining / DAY_MS);
  const hours = Math.floor((remaining % DAY_MS) / HOUR_MS);
  const minutes = Math.floor((remaining % HOUR_MS) / MINUTE_MS);
  if (days > 0) {
    return hours > 0 ? `残り ${days}日 ${hours}時間` : `残り ${days}日`;
  }
  if (hours > 0) {
    return minutes > 0 ? `残り ${hours}時間 ${minutes}分` : `残り ${hours}時間`;
  }
  return `残り ${minutes}分`;
}
