import { describe, expect, it } from "vitest";
import {
  type DropListItem,
  extendItem,
  isExpiringSoon,
  listFailure,
  listRemainingLabel,
  previewLabel,
  shouldReloadForPosition,
  visibleItems,
} from "./list";

// 座標・ID・中身はダミー値だけを使う。
const ID_A = "00000000-0000-4000-8000-00000000000a";
const ID_B = "00000000-0000-4000-8000-00000000000b";
const NOW = Date.parse("2026-01-01T00:00:00Z");
const MIN = 60 * 1000;
const HOUR = 60 * MIN;
const DAY = 24 * HOUR;

function item(id: string, expiresAt: number): DropListItem {
  return {
    id,
    expires_at: new Date(expiresAt).toISOString(),
    display_name: "なまえ",
    preview: { text: "あ", has_image: false, has_audio: false },
    display_position: { lat: 0, lng: 0 },
    in_range: null,
  };
}

describe("listFailure", () => {
  it.each([
    ["unauthorized", "login"],
    ["guidelines_required", "onboarding"],
    ["nickname_required", "onboarding"],
    ["internal_error", "retry"],
    ["network_error", "retry"],
    [undefined, "retry"],
  ] as const)("%s は %s", (code, kind) => {
    expect(listFailure(code).kind).toBe(kind);
  });
});

describe("previewLabel", () => {
  it("本文があれば本文（前後の空白は除く）", () => {
    expect(
      previewLabel({ text: " あいう ", has_image: true, has_audio: false }),
    ).toEqual({ text: "あいう", placeholder: false });
  });

  it.each([
    [true, true, "写真と音声のDrop"],
    [true, false, "写真のDrop"],
    [false, true, "音声のDrop"],
    [false, false, "Drop"],
  ])("本文がなければ、写真 %s・音声 %s で「%s」", (image, audio, text) => {
    expect(
      previewLabel({ text: null, has_image: image, has_audio: audio }),
    ).toEqual({ text, placeholder: true });
    expect(
      previewLabel({ text: "  ", has_image: image, has_audio: audio }).text,
    ).toBe(text);
  });
});

describe("listRemainingLabel", () => {
  it.each([
    [5 * DAY + 23 * HOUR, "残り 5日"],
    [3 * DAY, "残り 3日"],
    [3 * DAY - MIN, "残り 2日 23時間"],
    [DAY + 4 * HOUR + 30 * MIN, "残り 1日 4時間"],
    [DAY + 30 * MIN, "残り 1日"],
    [9 * HOUR + 59 * MIN, "残り 9時間"],
    [HOUR, "残り 1時間"],
    [40 * MIN + 59 * 1000, "残り 40分"],
    [MIN, "残り 1分"],
    [59 * 1000, "まもなく溶けます"],
  ])("残り %d ミリ秒は「%s」", (remaining, label) => {
    expect(listRemainingLabel(NOW + remaining, NOW)).toBe(label);
  });

  it("期限を過ぎていれば null", () => {
    expect(listRemainingLabel(NOW, NOW)).toBeNull();
    expect(listRemainingLabel(NOW - 1, NOW)).toBeNull();
  });
});

describe("isExpiringSoon", () => {
  it("3 時間未満なら true", () => {
    expect(isExpiringSoon(NOW + 3 * HOUR - 1, NOW)).toBe(true);
    expect(isExpiringSoon(NOW + 3 * HOUR, NOW)).toBe(false);
  });
});

describe("visibleItems", () => {
  it("寿命が尽きたものを除き、残り寿命が短い順に並べる", () => {
    const a = item(ID_A, NOW + 2 * HOUR);
    const b = item(ID_B, NOW + HOUR);
    const gone = item("00000000-0000-4000-8000-00000000000c", NOW);
    expect(visibleItems([a, gone, b], NOW).map((i) => i.id)).toEqual([
      ID_B,
      ID_A,
    ]);
  });

  it("同じ期限なら ID の順にする", () => {
    const a = item(ID_A, NOW + HOUR);
    const b = item(ID_B, NOW + HOUR);
    expect(visibleItems([b, a], NOW).map((i) => i.id)).toEqual([ID_A, ID_B]);
  });
});

describe("extendItem", () => {
  it("その行の寿命だけを書き換え、もとの一覧は変えない", () => {
    const items = [item(ID_A, NOW + HOUR), item(ID_B, NOW + HOUR)];
    const next = extendItem(items, ID_A, "2026-01-02T00:00:00Z");
    expect(next[0].expires_at).toBe("2026-01-02T00:00:00Z");
    expect(next[1]).toBe(items[1]);
    expect(items[0].expires_at).not.toBe("2026-01-02T00:00:00Z");
  });
});

describe("shouldReloadForPosition", () => {
  const here = { lat: 35.5667, lng: 139.4025 };
  // 緯度 0.0001 度はおよそ 11m。
  const moved = { lat: 35.5668, lng: 139.4025 };

  it("いま位置がなければ読み直さない", () => {
    expect(shouldReloadForPosition(here, null, 10)).toBe(false);
    expect(shouldReloadForPosition(null, null, 10)).toBe(false);
  });

  it("前に位置なしで読んでいて、位置が分かったら読み直す", () => {
    expect(shouldReloadForPosition(null, here, 10)).toBe(true);
  });

  it("しきい値以上動いたら読み直す", () => {
    expect(shouldReloadForPosition(here, here, 10)).toBe(false);
    expect(shouldReloadForPosition(here, moved, 10)).toBe(true);
    expect(shouldReloadForPosition(here, moved, 20)).toBe(false);
  });
});
