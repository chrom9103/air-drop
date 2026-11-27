// 自分の Drop（D1、FE-15、docs/pages/lists.md）の通信。一覧は GET /v1/me/drops、削除は DELETE /v1/drops/{id}
// （docs/api/v1/me.md、drops.md）。一覧で共通の形と決め方は lib/drop/list.ts。
// React やブラウザに依存しないので、node のテストで確かめる。
// 失敗の詳細（detail・本文・例外の内容）は返さない。画面に出せるのは code だけ（lib/api/client.ts）。

import { getErrorMessage } from "@/lib/api/error-messages";
import { deleteDrop } from "@/lib/api/generated/drops/drops";
import { listMyDrops } from "@/lib/api/generated/me/me";
import { isDropId } from "@/lib/overlay/query";
import { codeOf, type FetchList, positionQuery, toListOutcome } from "./list";

// GET /v1/me/drops。表示中で寿命が残っている自分の Drop を返す（非表示のものは返さない。#225）。
export const fetchMyDrops: FetchList = (position, signal) =>
  toListOutcome(() => listMyDrops(positionQuery(position), { signal }));

export type DeleteOutcome =
  { ok: true } | { ok: false; code: string | undefined };

// DELETE /v1/drops/{id}。成功は 204（仮。API-06-0）。例外も失敗として返し、投げない。
export async function deleteMyDrop(id: string): Promise<DeleteOutcome> {
  // ID はパスに入るので、uuid の形でなければ送らない。
  if (!isDropId(id)) return { ok: false, code: "not_found" };
  try {
    const res = await deleteDrop(id);
    if (res.status === 204) return { ok: true };
    return { ok: false, code: res.data.code };
  } catch (e) {
    return { ok: false, code: codeOf(e) };
  }
}

// 削除できなかったときに行の下に出す文言（デザインキャンバス「行の状態（正常系以外）」の案）。
export const DELETE_FAILED_MESSAGE =
  "削除できませんでした。少し待ってから試してください";

export type DeleteFailure =
  | { kind: "login" }
  | { kind: "onboarding" }
  // もう寿命が尽きていた・すでにない（403 forbidden・404）。行を消し、「このDropは空気に溶けました」を出す。
  | { kind: "gone"; message: string }
  // そのほか（429・500・通信の失敗など）。行の下に文言を出す。
  | { kind: "retry"; message: string };

export function deleteFailure(code: string | undefined): DeleteFailure {
  switch (code) {
    case "unauthorized":
      return { kind: "login" };
    case "guidelines_required":
    case "nickname_required":
      return { kind: "onboarding" };
    // 一覧に出すのは自分の Drop だけなので、403 forbidden は寿命が尽きていたか非表示になったとき（docs/api/v1/drops.md）。
    case "forbidden":
    case "not_found":
      return { kind: "gone", message: getErrorMessage("not_found") };
    default:
      return { kind: "retry", message: DELETE_FAILED_MESSAGE };
  }
}
