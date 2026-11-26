import { GUIDELINES_INTRO, GUIDELINES_SECTIONS } from "@/lib/guidelines";

type GuidelinesContentProps = {
  // 節の見出しのレベル。A4 の中では h3、/guidelines のページでは h2 にする。
  headingLevel: "h2" | "h3";
};

// ガイドラインの本文（導入文と各節）。A4 と /guidelines で同じ文面を出すために共通にする
// （docs/pages/guidelines/index.md）。文面は lib/guidelines（CON-01）から読む。
// 外側の枠（スクロールや余白）は呼び出し側で決める。
// 本文の文字の大きさと行の高さは呼び出し側の枠で決める。
// 節の見出しは、A4（h3）では枠の本文と同じ 14px、ページ（h2）では 16px にする。
export function GuidelinesContent({ headingLevel }: GuidelinesContentProps) {
  const Heading = headingLevel;
  return (
    <>
      <p className="m-0 text-ink-sub">{GUIDELINES_INTRO}</p>
      {GUIDELINES_SECTIONS.map((section) => (
        <div key={section.heading} className="flex flex-col gap-1.5">
          <Heading
            className={
              headingLevel === "h2"
                ? "m-0 text-[16px] font-bold text-ink"
                : "m-0 text-[14px] font-bold text-ink"
            }
          >
            {section.heading}
          </Heading>
          <ul className="m-0 flex list-disc flex-col gap-1.5 pl-5">
            {section.items.map((item) => (
              <li key={item}>{item}</li>
            ))}
          </ul>
        </div>
      ))}
    </>
  );
}
