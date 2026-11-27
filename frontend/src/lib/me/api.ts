// 自分の状態・同意・ニックネーム（API-01）と、アカウント削除（API-10）の通信（docs/api/v1/me.md）。
// Orval が生成した関数を呼び、画面で扱いやすい形（成功なら me、失敗なら code）にそろえる。
// 失敗の詳細（detail・本文・例外の内容）は返さない。画面に出せるのは code だけ（lib/api/client.ts）。
import { ApiClientError } from "../api/client";
import {
  agreeGuidelines,
  type agreeGuidelinesResponse,
  deleteMe,
  getMe,
  type getMeResponse,
  updateMe,
  type updateMeResponse,
} from "../api/generated/me/me";
import type { MeState } from "../api/generated/models";

export type { MeState };

// 失敗を表す。code は docs/api/README.md §5 のエラーコード（通信の失敗は network_error）。
// code が分からない失敗（JSON で code が返らなかった応答、想定外の例外）では undefined。
export type MeError = { ok: false; code: string | undefined };

export type MeResult = { ok: true; me: MeState } | MeError;

type MeResponse = getMeResponse | agreeGuidelinesResponse | updateMeResponse;

// request の結果を MeResult にする。例外も失敗として返し、投げない。
// 呼び出し側（画面）が、例外のときに状態を戻し忘れないようにするため。
async function toResult(request: () => Promise<MeResponse>): Promise<MeResult> {
  try {
    const res = await request();
    if (res.status === 200) {
      return { ok: true, me: res.data };
    }
    return { ok: false, code: res.data.code };
  } catch (e) {
    return {
      ok: false,
      code: e instanceof ApiClientError ? e.code : undefined,
    };
  }
}

// GET /v1/me。ガイドラインに未同意でも使える。
export function fetchMe(): Promise<MeResult> {
  return toResult(() => getMe());
}

// POST /v1/me/guidelines-agreement。成功すると GET /v1/me と同じ形を返す（仮）。
export function agreeToGuidelines(): Promise<MeResult> {
  return toResult(() => agreeGuidelines());
}

// PATCH /v1/me。同意の前は 403 guidelines_required、範囲外は 400 invalid_request。
// 前後の空白はサーバーでも除く。
export function updateNickname(nickname: string): Promise<MeResult> {
  return toResult(() => updateMe({ nickname }));
}

export type DeleteAccountResult = { ok: true } | MeError;

// DELETE /v1/me。成功は 204（本文なし）。404 not_found（すでに消えている）は失敗として code を返し、
// 消えたものとして扱うかは呼び出し側（lib/settings/account.ts）で決める。例外は投げない。
export async function deleteAccount(): Promise<DeleteAccountResult> {
  try {
    const res = await deleteMe();
    if (res.status === 204) {
      return { ok: true };
    }
    return { ok: false, code: res.data.code };
  } catch (e) {
    return {
      ok: false,
      code: e instanceof ApiClientError ? e.code : undefined,
    };
  }
}
