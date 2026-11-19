import { describe, expect, it } from "vitest";
import {
  AUTO_HIDE_REPORT_COUNT,
  GUIDELINES_INTRO,
  GUIDELINES_SECTIONS,
  REPORT_REASONS,
} from "./index";

describe("guidelines / report config (DEC-07 & CON-01)", () => {
  it("通報の理由コードが6件定義され、重複や空文字がない", () => {
    const codes = REPORT_REASONS.map((r) => r.code);
    expect(codes).toEqual([
      "targets_person",
      "personal_info",
      "inappropriate_content",
      "copyright_violation",
      "spam",
      "other",
    ]);
    expect(new Set(codes).size).toBe(codes.length);
    for (const r of REPORT_REASONS) {
      expect(r.label.trim().length).toBeGreaterThan(0);
    }
  });

  it("自動非表示の件数が3件で、ガイドライン本文にも反映されている", () => {
    expect(AUTO_HIDE_REPORT_COUNT).toBe(3);
    const allItems = GUIDELINES_SECTIONS.flatMap((s) => s.items);
    expect(
      allItems.some((item) =>
        item.includes(`${AUTO_HIDE_REPORT_COUNT}件に達した`),
      ),
    ).toBe(true);
  });

  it("ガイドラインの導入文と各セクションが空でない", () => {
    expect(GUIDELINES_INTRO.trim().length).toBeGreaterThan(0);
    expect(GUIDELINES_SECTIONS.length).toBe(6);
    for (const section of GUIDELINES_SECTIONS) {
      expect(section.heading.trim().length).toBeGreaterThan(0);
      expect(section.items.length).toBeGreaterThan(0);
      for (const item of section.items) {
        expect(item.trim().length).toBeGreaterThan(0);
      }
    }
  });
});
