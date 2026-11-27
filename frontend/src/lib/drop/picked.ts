// 拾った Drop（D2、FE-16、docs/pages/lists.md）の通信。一覧は GET /v1/me/catches（docs/api/v1/me.md）。
// 一覧で共通の形と決め方は lib/drop/list.ts。
// 失敗の詳細（detail・本文・例外の内容）は返さない。画面に出せるのは code だけ（lib/api/client.ts）。

import { listMyCatches } from "@/lib/api/generated/me/me";
import { type FetchList, positionQuery, toListOutcome } from "./list";

// GET /v1/me/catches。拾った Drop のうち、表示中で寿命が残っているものを返す
// （拾った後に非表示になった・投稿者が消したものは返さない）。
export const fetchMyCatches: FetchList = (position, signal) =>
  toListOutcome(() => listMyCatches(positionQuery(position), { signal }));
