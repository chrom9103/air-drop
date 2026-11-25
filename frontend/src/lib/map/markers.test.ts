import { describe, expect, it, vi } from "vitest";
import {
  applyChange,
  applySnapshot,
  createMarkerSync,
  type DropMarker,
  EMPTY_MARKERS,
  type MarkerSet,
  markerStage,
  parseMarkerRow,
  toMarkerChange,
  visibleMarkers,
} from "./markers";

// 座標と ID はダミー値だけを使う。
const A = "00000000-0000-4000-8000-00000000000a";
const B = "00000000-0000-4000-8000-00000000000b";
const HOUR = 60 * 60 * 1000;
const NOW = Date.parse("2026-01-01T00:00:00Z");

function marker(id: string, hours: number): DropMarker {
  return { id, lat: 0, lng: 0, expiresAt: NOW + hours * HOUR };
}

function row(id: string, expiresAt = "2026-01-02T00:00:00Z") {
  return { drop_id: id, lat: 1, lng: 2, expires_at: expiresAt };
}

describe("parseMarkerRow", () => {
  it("行を粒に変える。ID は小文字にそろえる", () => {
    expect(parseMarkerRow(row(A.toUpperCase()))).toEqual({
      id: A,
      lat: 1,
      lng: 2,
      expiresAt: Date.parse("2026-01-02T00:00:00Z"),
    });
  });

  it.each([
    null,
    "x",
    { ...row(A), drop_id: "abc" },
    { ...row(A), lat: "1" },
    { ...row(A), lng: Number.NaN },
    { ...row(A), expires_at: "not a date" },
    { drop_id: A, lat: 1, lng: 2 },
  ])("形の合わない行（%j）は null", (value) => {
    expect(parseMarkerRow(value)).toBeNull();
  });
});

describe("toMarkerChange", () => {
  it.each(["INSERT", "UPDATE"])("%s は粒を足すか置き換える", (eventType) => {
    expect(toMarkerChange({ eventType, new: row(A), old: {} })).toEqual({
      kind: "upsert",
      marker: parseMarkerRow(row(A)),
    });
  });

  it("DELETE は主キーだけで消す", () => {
    expect(
      toMarkerChange({ eventType: "DELETE", new: {}, old: { drop_id: A } }),
    ).toEqual({ kind: "delete", id: A });
  });

  it("形の合わない通知は null", () => {
    expect(
      toMarkerChange({ eventType: "INSERT", new: { drop_id: A }, old: {} }),
    ).toBeNull();
    expect(
      toMarkerChange({ eventType: "DELETE", new: {}, old: {} }),
    ).toBeNull();
    expect(toMarkerChange({ eventType: "TRUNCATE", new: {}, old: {} })).toBe(
      null,
    );
  });
});

describe("applyChange・applySnapshot", () => {
  it("足す・置き換える・消す。もとの一覧は変えない", () => {
    const before: MarkerSet = new Map([[A, marker(A, 10)]]);
    const after = applyChange(before, {
      kind: "upsert",
      marker: marker(A, 20),
    });
    expect(after.get(A)?.expiresAt).toBe(NOW + 20 * HOUR);
    expect(before.get(A)?.expiresAt).toBe(NOW + 10 * HOUR);
    expect(applyChange(after, { kind: "delete", id: A }).size).toBe(0);
  });

  it("全件の上に、読んでいる間に届いた変更を順に当てる", () => {
    const set = applySnapshot(
      [marker(A, 10)],
      [
        { kind: "upsert", marker: marker(B, 5) },
        { kind: "upsert", marker: marker(A, 13) },
        { kind: "delete", id: B },
      ],
    );
    expect([...set.values()]).toEqual([marker(A, 13)]);
  });
});

describe("markerStage", () => {
  it.each([
    [0.5, 0],
    [2.99, 0],
    [3, 1],
    [23.99, 1],
    [24, 2],
    [71.99, 2],
    [72, 3],
    [24 * 7, 3],
  ])("残り %d 時間は段階 %d（境目は下の値を含む）", (hours, stage) => {
    expect(markerStage(NOW + hours * HOUR, NOW)).toBe(stage);
  });

  it("期限を過ぎていれば null", () => {
    expect(markerStage(NOW, NOW)).toBeNull();
    expect(markerStage(NOW - 1, NOW)).toBeNull();
  });
});

describe("visibleMarkers", () => {
  it("期限を過ぎた粒は出さず、残りに段階を付ける", () => {
    const set: MarkerSet = new Map([
      [A, marker(A, 30)],
      [B, marker(B, -1)],
    ]);
    expect(visibleMarkers(set, NOW)).toEqual([{ ...marker(A, 30), stage: 2 }]);
  });

  it("手元で消した粒も、あとで寿命が延びたと届けば出し直す", () => {
    let set: MarkerSet = new Map([[A, marker(A, -0.1)]]);
    expect(visibleMarkers(set, NOW)).toEqual([]);
    set = applyChange(set, { kind: "upsert", marker: marker(A, 2.9) });
    expect(visibleMarkers(set, NOW)).toEqual([{ ...marker(A, 2.9), stage: 0 }]);
  });
});

describe("createMarkerSync", () => {
  it("全件が読めたら、その間に届いた変更を当てて知らせる", () => {
    const onUpdate = vi.fn();
    const sync = createMarkerSync(onUpdate);
    const token = sync.begin();
    sync.change({ kind: "upsert", marker: marker(B, 5) });
    sync.finish(token, [marker(A, 10)]);
    const last = onUpdate.mock.lastCall?.[0] as MarkerSet;
    expect([...last.keys()].sort()).toEqual([A, B]);
  });

  it("読んでいる途中でも、届いた変更はすぐ当てる", () => {
    const onUpdate = vi.fn();
    const sync = createMarkerSync(onUpdate);
    sync.begin();
    sync.change({ kind: "upsert", marker: marker(A, 10) });
    expect((onUpdate.mock.lastCall?.[0] as MarkerSet).has(A)).toBe(true);
  });

  it("読み直すときも、読み終えるまでは前の一覧を出し続ける", () => {
    const onUpdate = vi.fn();
    const sync = createMarkerSync(onUpdate);
    sync.finish(sync.begin(), [marker(A, 10)]);
    onUpdate.mockClear();
    sync.begin();
    expect(onUpdate).not.toHaveBeenCalled();
  });

  it("新しく読み始めたあとに、古い読み込みが終わっても無視する", () => {
    const onUpdate = vi.fn();
    const sync = createMarkerSync(onUpdate);
    const old = sync.begin();
    const latest = sync.begin();
    sync.finish(old, [marker(A, 10)]);
    expect(onUpdate).not.toHaveBeenCalled();
    sync.finish(latest, [marker(B, 10)]);
    expect([...(onUpdate.mock.lastCall?.[0] as MarkerSet).keys()]).toEqual([B]);
  });

  it("読めなければ、いまの一覧のまま（変更は当たっている）", () => {
    const onUpdate = vi.fn();
    const sync = createMarkerSync(onUpdate);
    sync.finish(sync.begin(), [marker(A, 10)]);
    const token = sync.begin();
    sync.change({ kind: "upsert", marker: marker(B, 5) });
    onUpdate.mockClear();
    sync.finish(token, null);
    expect(onUpdate).not.toHaveBeenCalled();
  });

  it("読み終えたあとの変更は、取っておかずに当てる", () => {
    const onUpdate = vi.fn();
    const sync = createMarkerSync(onUpdate);
    const token = sync.begin();
    sync.finish(token, []);
    sync.change({ kind: "upsert", marker: marker(A, 10) });
    // 同じ番号でもう一度 finish が来ても、何もしない。
    onUpdate.mockClear();
    sync.finish(token, []);
    expect(onUpdate).not.toHaveBeenCalled();
  });

  it("はじめは空", () => {
    expect(EMPTY_MARKERS.size).toBe(0);
  });
});
