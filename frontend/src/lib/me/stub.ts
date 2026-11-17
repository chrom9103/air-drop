// API-01（/v1/me）のスタブ。実装が入るまでの仮の実装で、通信はしない。
// 状態はこのタブのメモリだけに持つ（再読み込みで消える）。
// 個人情報（ニックネーム）を localStorage などに残さないためでもある。
// API-01 の PR で、生成された Fetch 関数に置き換え、このファイルを消す。
import { checkNickname } from "./nickname";
import type { Me, MeResult } from "./types";

let state: Me = {
  role: "user",
  nickname: null,
  guidelines_agreed: false,
  suspended: false,
  o2: { ready: true, ready_at: null },
};

export async function getMe(): Promise<MeResult> {
  return { ok: true, me: { ...state } };
}

// POST /v1/me/guidelines-agreement に当たる。
export async function agreeToGuidelines(): Promise<MeResult> {
  state = { ...state, guidelines_agreed: true };
  return { ok: true, me: { ...state } };
}

// PATCH /v1/me に当たる。同意の前は 403 guidelines_required。
export async function updateNickname(raw: string): Promise<MeResult> {
  if (!state.guidelines_agreed) {
    return { ok: false, status: 403, code: "guidelines_required" };
  }
  const check = checkNickname(raw);
  if (!check.ok) {
    return { ok: false, status: 400, code: "invalid_request" };
  }
  state = { ...state, nickname: check.value };
  return { ok: true, me: { ...state } };
}

// テスト用に状態を戻す。
export function resetMeStub(): void {
  state = {
    role: "user",
    nickname: null,
    guidelines_agreed: false,
    suspended: false,
    o2: { ready: true, ready_at: null },
  };
}
