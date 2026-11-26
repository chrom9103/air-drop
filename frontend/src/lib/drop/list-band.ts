// 一覧（D1・D2）の上の帯に何を出すか（デザインキャンバス「D1・D2 の正常系以外」）。
// React やブラウザに依存しないので、node のテストで確かめる。

import {
  type ActionBlock,
  actionBlockMessage,
} from "@/lib/location/action-block";

const MINUTE_MS = 60 * 1000;
const HOUR_MS = 60 * MINUTE_MS;

export type ListBand =
  // オフライン。前に読めた一覧があれば、いつ読んだものかを添える。
  | { kind: "offline"; body: string }
  // 一覧を読み込めない。loaded：一度でも読めているか（読めていれば一覧を残し、帯の中で読み直せる）。
  | { kind: "failed"; loaded: boolean }
  // 現在地が分からず、25m 以内かを出せない。
  | { kind: "no_position"; body: string };

export type ListBandInput = {
  online: boolean;
  // 最後の読み込みに失敗したか。
  failed: boolean;
  // 最後に読めた時刻。一度も読めていなければ null。
  loadedAt: number | null;
  // 位置の問題。行がないとき（帯を出す意味がないとき）は null を渡す。
  block: ActionBlock | null;
  now: number;
};

// 一覧そのものの問題を 1 つだけ返す。優先する順は、オフライン → 読み込めない → 現在地が分からない。なければ null。
export function listBand({
  online,
  failed,
  loadedAt,
  block,
  now,
}: ListBandInput): ListBand | null {
  if (!online) {
    return {
      kind: "offline",
      body:
        loadedAt === null
          ? "つながると、自動で読み込みます"
          : `${loadedAgoLabel(loadedAt, now)}。つながると、自動で読み込み直します`,
    };
  }
  if (failed) return { kind: "failed", loaded: loadedAt !== null };
  // 位置を渡せないと in_range が null になる。探している途中は出さない（すぐ分かることが多いため）。
  if (
    block &&
    (block.kind === "denied" ||
      block.kind === "unsupported" ||
      (block.kind === "no_position" && !block.searching))
  ) {
    return {
      kind: "no_position",
      body: `中身は読めます。${actionBlockMessage(block, "o2").hint}`,
    };
  }
  return null;
}

// オフラインの帯の「○分前に読み込んだ一覧です」。1 分未満は「1分以内に」、1 時間以上は「○時間前に」。
export function loadedAgoLabel(loadedAt: number, now: number): string {
  const elapsed = now - loadedAt;
  if (elapsed < MINUTE_MS) return "1分以内に読み込んだ一覧です";
  if (elapsed < HOUR_MS) {
    return `${Math.floor(elapsed / MINUTE_MS)}分前に読み込んだ一覧です`;
  }
  return `${Math.floor(elapsed / HOUR_MS)}時間前に読み込んだ一覧です`;
}
