// 地図の光の粒（drop_markers）の一覧と、その書き換え（FE-07）。
// React やブラウザに依存しないので、node のテストで確かめる。
// drop_markers が持つのは、ぼかした位置と寿命だけ（docs/db.md）。それでも位置なので console には出さない。

import { isDropId } from "@/lib/overlay/query";

export type DropMarker = {
  id: string;
  lat: number;
  lng: number;
  // 寿命が尽きる時刻（ミリ秒）。
  expiresAt: number;
};

// 知っている粒の一覧。期限を過ぎた粒も、サーバーから削除が届くまでは残す。
// 期限の前に O2 を受けて延びていた（あとから UPDATE が届いた）ときに、出し直せるようにするため。
// 画面に出すのは visibleMarkers で期限の残っているものだけ。
export type MarkerSet = ReadonlyMap<string, DropMarker>;

export const EMPTY_MARKERS: MarkerSet = new Map();

export type MarkerChange =
  { kind: "upsert"; marker: DropMarker } | { kind: "delete"; id: string };

// drop_markers の行（supabase-js・Realtime から届く形）を確かめて変換する。形が合わなければ null。
export function parseMarkerRow(row: unknown): DropMarker | null {
  if (typeof row !== "object" || row === null) return null;
  const r = row as Record<string, unknown>;
  if (typeof r.drop_id !== "string" || !isDropId(r.drop_id)) return null;
  if (typeof r.lat !== "number" || !Number.isFinite(r.lat)) return null;
  if (typeof r.lng !== "number" || !Number.isFinite(r.lng)) return null;
  if (typeof r.expires_at !== "string") return null;
  const expiresAt = Date.parse(r.expires_at);
  if (!Number.isFinite(expiresAt)) return null;
  return { id: r.drop_id.toLowerCase(), lat: r.lat, lng: r.lng, expiresAt };
}

// Realtime（postgres_changes）の通知を、一覧の変更にする。分からないものは null。
// DELETE で届くのは主キー（drop_id）だけ（既定の replica identity のため。推定）。
export function toMarkerChange(payload: {
  eventType: string;
  new: unknown;
  old: unknown;
}): MarkerChange | null {
  if (payload.eventType === "INSERT" || payload.eventType === "UPDATE") {
    const marker = parseMarkerRow(payload.new);
    return marker ? { kind: "upsert", marker } : null;
  }
  if (payload.eventType === "DELETE") {
    const old = payload.old as Record<string, unknown> | null;
    const id = old?.drop_id;
    if (typeof id !== "string" || !isDropId(id)) return null;
    return { kind: "delete", id: id.toLowerCase() };
  }
  return null;
}

// 変更を当てた新しい一覧を返す（もとの一覧は変えない）。
export function applyChange(set: MarkerSet, change: MarkerChange): MarkerSet {
  const next = new Map(set);
  if (change.kind === "upsert") next.set(change.marker.id, change.marker);
  else next.delete(change.id);
  return next;
}

// 全件から一覧を作り直し、読んでいる間に届いた変更を順に当てる。
export function applySnapshot(
  markers: readonly DropMarker[],
  pending: readonly MarkerChange[],
): MarkerSet {
  let set: MarkerSet = new Map(markers.map((m) => [m.id, m]));
  for (const change of pending) set = applyChange(set, change);
  return set;
}

// 残り寿命の段階（visual-design.md 3.1、requirements.md 3.1）。境目は下の値を含む。
// 0：3 時間未満、1：3〜24 時間、2：1〜3 日、3：3〜7 日。
export type MarkerStage = 0 | 1 | 2 | 3;

const HOUR_MS = 60 * 60 * 1000;

// 期限を過ぎていれば null。
export function markerStage(
  expiresAt: number,
  now: number,
): MarkerStage | null {
  const remaining = expiresAt - now;
  if (remaining <= 0) return null;
  if (remaining < 3 * HOUR_MS) return 0;
  if (remaining < 24 * HOUR_MS) return 1;
  if (remaining < 72 * HOUR_MS) return 2;
  return 3;
}

export type VisibleMarker = DropMarker & { stage: MarkerStage };

// 画面に出す粒。期限を過ぎた粒は先に消す（サーバーの削除は 5 分ごとにしか届かないため。docs/db.md）。
export function visibleMarkers(set: MarkerSet, now: number): VisibleMarker[] {
  const visible: VisibleMarker[] = [];
  for (const marker of set.values()) {
    const stage = markerStage(marker.expiresAt, now);
    if (stage !== null) visible.push({ ...marker, stage });
  }
  return visible;
}

// 全件の読み込みと、そのあいだに届く変更の順序を扱う。
// - begin：全件を読み始める（購読がつながったとき、つなぎ直したとき、画面が表に戻ったとき）。返す番号を finish に渡す。
// - change：Realtime の変更。いまの一覧にすぐ当て、読んでいる途中なら取っておく。
// - finish：全件が読めたら、全件の上に取っておいた変更を順に当てる。読めなければ（null）いまの一覧のまま。
//   新しく begin したあとに、古い読み込みが終わっても無視する。
export type MarkerSync = {
  begin: () => number;
  change: (change: MarkerChange) => void;
  finish: (token: number, markers: readonly DropMarker[] | null) => void;
};

export function createMarkerSync(
  onUpdate: (set: MarkerSet) => void,
): MarkerSync {
  let set: MarkerSet = EMPTY_MARKERS;
  let token = 0;
  let pending: MarkerChange[] | null = null;

  function update(next: MarkerSet) {
    set = next;
    onUpdate(set);
  }

  return {
    begin() {
      token += 1;
      pending = [];
      return token;
    },
    change(change) {
      pending?.push(change);
      update(applyChange(set, change));
    },
    finish(t, markers) {
      if (t !== token || pending === null) return;
      const changes = pending;
      pending = null;
      if (markers) update(applySnapshot(markers, changes));
    },
  };
}
