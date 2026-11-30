import { describe, expect, it } from "vitest";
import type { AdminDrop, AdminReportItem } from "@/lib/api/generated/models";
import {
  detailLabel,
  dropBadge,
  dropSummary,
  emptyMessage,
  formatLoadedAt,
  formatReportedAt,
  openCount,
  parseReportId,
  parseTab,
  reasonLabel,
  reportsOfSameDrop,
  tabStatus,
} from "./view";

function drop(overrides: Partial<AdminDrop> = {}): AdminDrop {
  return {
    id: "00000000-0000-4000-8000-000000000001",
    display_name: "テスト",
    body_text: "本文",
    image_url: null,
    audio_url: null,
    status: "active",
    report_count: 1,
    ...overrides,
  };
}

function item(id: number, d: AdminDrop = drop()): AdminReportItem {
  return {
    id,
    reason: "spam",
    detail: null,
    created_at: "2026-11-29T12:40:00Z",
    drop: d,
  };
}

describe("parseTab・tabStatus", () => {
  it("知らない値・省略は未対応にする", () => {
    expect(parseTab(null)).toBe("open");
    expect(parseTab("x")).toBe("open");
    expect(parseTab("dismissed")).toBe("dismissed");
    expect(parseTab("all")).toBe("all");
  });

  it("すべては status を省略する", () => {
    expect(tabStatus("all")).toBeUndefined();
    expect(tabStatus("actioned")).toBe("actioned");
  });
});

describe("parseReportId", () => {
  it("正の整数だけを読む", () => {
    expect(parseReportId("42")).toBe(42);
    expect(parseReportId(null)).toBeNull();
    expect(parseReportId("0")).toBeNull();
    expect(parseReportId("-1")).toBeNull();
    expect(parseReportId("1.5")).toBeNull();
    expect(parseReportId("abc")).toBeNull();
    expect(parseReportId("99999999999999999")).toBeNull();
  });
});

describe("emptyMessage", () => {
  it("タブごとに文言を変える", () => {
    expect(emptyMessage("open")).toBe("未対応の通報はありません");
    expect(emptyMessage("all")).toBe("通報はありません");
  });
});

describe("reasonLabel・detailLabel", () => {
  it("理由は通報の画面と同じ文言にする", () => {
    expect(reasonLabel("spam")).toBe("宣伝・勧誘・スパム");
  });

  it("補足がなければ（補足なし）と出す", () => {
    expect(detailLabel(null)).toBe("（補足なし）");
    expect(detailLabel("  ")).toBe("（補足なし）");
    expect(detailLabel("顔が写っている")).toBe("顔が写っている");
  });
});

describe("dropBadge", () => {
  it("表示中・自動で非表示・非表示を分ける", () => {
    expect(dropBadge(drop())).toEqual({ label: "表示中", tone: "neutral" });
    expect(dropBadge(drop({ status: "hidden", report_count: 3 }))).toEqual({
      label: "非表示（自動）",
      tone: "warning",
    });
    expect(dropBadge(drop({ status: "hidden", report_count: 0 }))).toEqual({
      label: "非表示",
      tone: "neutral",
    });
  });
});

describe("dropSummary", () => {
  it("写真・音声の印を頭に付け、改行は空白にする", () => {
    expect(
      dropSummary(
        drop({ image_url: "https://example.com/i", body_text: "a\nb" }),
      ),
    ).toBe("（写真）a b");
    expect(
      dropSummary(
        drop({ audio_url: "https://example.com/a", body_text: null }),
      ),
    ).toBe("（音声）");
    expect(dropSummary(drop({ body_text: null }))).toBe("（中身なし）");
  });
});

describe("reportsOfSameDrop", () => {
  it("同じDropへの通報を並びのまま返す", () => {
    const a = drop();
    const b = drop({ id: "00000000-0000-4000-8000-000000000002" });
    const items = [item(3, a), item(2, b), item(1, a)];
    expect(reportsOfSameDrop(items, a.id).map((i) => i.id)).toEqual([3, 1]);
  });
});

describe("openCount", () => {
  it("未対応のタブで読めたときだけ数える", () => {
    expect(openCount("open", [item(1), item(2)])).toBe(2);
    expect(openCount("open", null)).toBeNull();
    expect(openCount("all", [item(1)])).toBeNull();
  });
});

describe("formatReportedAt・formatLoadedAt", () => {
  it("月/日 時:分 で出す", () => {
    expect(formatReportedAt("2026-11-29T12:40:00Z", "Asia/Tokyo")).toBe(
      "11/29 21:40",
    );
    expect(formatReportedAt("2026-11-28T00:05:00Z", "Asia/Tokyo")).toBe(
      "11/28 09:05",
    );
    expect(formatReportedAt("x")).toBe("");
  });

  it("読み込んだ時刻を出す", () => {
    expect(
      formatLoadedAt(Date.parse("2026-11-29T13:18:00Z"), "Asia/Tokyo"),
    ).toBe("22:18 に読み込み");
  });
});
