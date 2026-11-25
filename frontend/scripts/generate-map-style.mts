// 地図のスタイルを作る（FE-06）。`npm run generate:map-style` で実行する。
// OpenFreeMap の Positron を取ってきて、src/lib/map/style.ts の上書きを当て、public/map/style.json に書き出す。
// 書き出した JSON もコミットし、見た目を固定する。Positron の修正を取り込むときは、生成し直して差分を確かめる。
// タイル・文字の形・アイコンの URL は書き換えない（OpenFreeMap から読む）。
import { mkdir, writeFile } from "node:fs/promises";
import path from "node:path";
import {
  buildMapStyle,
  type MapStyle,
  POSITRON_STYLE_URL,
} from "../src/lib/map/style.ts";

const OUTPUT = path.resolve(import.meta.dirname, "../public/map/style.json");

const res = await fetch(POSITRON_STYLE_URL);
if (!res.ok) {
  throw new Error(`Positron を取得できませんでした（HTTP ${res.status}）`);
}
const base = (await res.json()) as MapStyle;

await mkdir(path.dirname(OUTPUT), { recursive: true });
await writeFile(OUTPUT, `${JSON.stringify(buildMapStyle(base), null, 2)}\n`);
console.log(`書き出しました：${path.relative(process.cwd(), OUTPUT)}`);
