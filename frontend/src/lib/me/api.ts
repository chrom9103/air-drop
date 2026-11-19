// 自分の状態・同意・ニックネーム（API-01、docs/api/v1/me.md）の通信。
// Orval が生成した関数を呼び、画面で扱いやすい形（成功なら me、失敗なら status と code）にそろえる。
// 失敗の詳細（detail・本文・例外の内容）は返さない。画面に出せるのは code だけ（lib/api/client.ts）。
import { ApiClientError } from "../api/client";
import {
  agreeGuidelines,
  type agreeGuidelinesResponse,
  getMe,
  type getMeResponse,
  updateMe,
  type updateMeResponse,
} from "../api/generated/me/me";
import type { MeState } from "../api/generated/models";

export type { MeState };

// 失敗を表す。code は docs/api/README.md §5 のエラーコード（通信の失敗は network_error）。
// JSON で code が返らなかった応答では undefined になる。
export type MeError = {
  ok: false;
  status?: number;
  code?: string;
};

export type MeResult = { ok: true; me: MeState } | MeError;

type MeResponse = getMeResponse | agreeGuidelinesResponse | updateMeResponse;

async function toResult(request: () => Promise<MeResponse>): Promise<MeResult> {
  try {
    const res = await request();
    if (res.status === 200) {
      return { ok: true, me: res.data };
    }
    return { ok: false, status: res.status, code: res.data.code };
  } catch (e) {
    if (e instanceof ApiClientError) {
      return { ok: false, status: e.status, code: e.code };
    }
    throw e;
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
