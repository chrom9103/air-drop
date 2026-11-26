import { describe, expect, it } from "vitest";
import { listBand, loadedAgoLabel } from "./list-band";

const NOW = Date.parse("2026-01-01T00:00:00Z");
const MIN = 60 * 1000;
const HOUR = 60 * MIN;

const base = {
  online: true,
  failed: false,
  loadedAt: NOW - 8 * MIN,
  block: null,
  now: NOW,
};

describe("listBand", () => {
  it("問題がなければ null", () => {
    expect(listBand(base)).toBeNull();
  });

  it("オフラインがいちばん先。前に読めていれば、いつ読んだかを添える", () => {
    expect(
      listBand({
        ...base,
        online: false,
        failed: true,
        block: { kind: "denied" },
      }),
    ).toEqual({
      kind: "offline",
      body: "8分前に読み込んだ一覧です。つながると、自動で読み込み直します",
    });
  });

  it("一度も読めていないオフラインは、読み込むことだけを伝える", () => {
    expect(listBand({ ...base, online: false, loadedAt: null })).toEqual({
      kind: "offline",
      body: "つながると、自動で読み込みます",
    });
  });

  it("読み込めないときは、一度でも読めているかを返す", () => {
    expect(
      listBand({ ...base, failed: true, block: { kind: "denied" } }),
    ).toEqual({ kind: "failed", loaded: true });
    expect(listBand({ ...base, failed: true, loadedAt: null })).toEqual({
      kind: "failed",
      loaded: false,
    });
  });

  it("拒否・使えないブラウザ・取得できないときは、現在地が分からない帯", () => {
    expect(listBand({ ...base, block: { kind: "denied" } })).toEqual({
      kind: "no_position",
      body: "中身は読めます。ブラウザの設定から位置情報を許可すると、O2を送れるようになります",
    });
    expect(listBand({ ...base, block: { kind: "unsupported" } })?.kind).toBe(
      "no_position",
    );
    expect(
      listBand({ ...base, block: { kind: "no_position", searching: false } })
        ?.kind,
    ).toBe("no_position");
  });

  it("探している途中・誤差・キャンパスの外は帯を出さない（O2 ボタンの理由で出す）", () => {
    expect(
      listBand({ ...base, block: { kind: "no_position", searching: true } }),
    ).toBeNull();
    expect(
      listBand({ ...base, block: { kind: "low_accuracy", accuracyM: 80 } }),
    ).toBeNull();
    expect(listBand({ ...base, block: { kind: "out_of_campus" } })).toBeNull();
  });
});

describe("loadedAgoLabel", () => {
  it.each([
    [30 * 1000, "1分以内に読み込んだ一覧です"],
    [-5 * 1000, "1分以内に読み込んだ一覧です"],
    [8 * MIN, "8分前に読み込んだ一覧です"],
    [2 * HOUR + 5 * MIN, "2時間前に読み込んだ一覧です"],
  ])("%d ミリ秒前は「%s」", (elapsed, label) => {
    expect(loadedAgoLabel(NOW - elapsed, NOW)).toBe(label);
  });
});
