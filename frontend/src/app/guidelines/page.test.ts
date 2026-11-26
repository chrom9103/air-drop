import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { describe, expect, it } from "vitest";
import { GUIDELINES_INTRO, GUIDELINES_SECTIONS } from "@/lib/guidelines";
import GuidelinesPage, { metadata } from "./page";

// HTML の特殊文字を、renderToStaticMarkup と同じ形に直す。
function escapeHtml(text: string): string {
  return text
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#x27;");
}

describe("/guidelines（FE-21）", () => {
  const html = renderToStaticMarkup(createElement(GuidelinesPage));

  it("見出しを h1 で 1 つだけ出す", () => {
    expect(html.match(/<h1[\s>]/g)).toHaveLength(1);
    expect(html).toMatch(/<h1[^>]*>ガイドライン<\/h1>/);
  });

  it("CON-01 の導入文・各節の見出し（h2）・すべての項目を出す", () => {
    expect(html).toContain(escapeHtml(GUIDELINES_INTRO));
    for (const section of GUIDELINES_SECTIONS) {
      expect(html).toContain(`>${escapeHtml(section.heading)}</h2>`);
      for (const item of section.items) {
        expect(html).toContain(`<li>${escapeHtml(item)}</li>`);
      }
    }
    expect(html.match(/<h2[\s>]/g)).toHaveLength(GUIDELINES_SECTIONS.length);
  });

  it("アプリのトップ（/）へのリンクを出す", () => {
    expect(html).toMatch(/<a[^>]*href="\/"[^>]*>AirDrop を開く<\/a>/);
  });

  it("ページの題名を付ける", () => {
    expect(metadata.title).toBe("ガイドライン | AirDrop");
  });
});
