// 地図の上に重ねる画面（シート・モーダル）を、クエリで表す（docs/pages/index.md）。
// クエリは戻るボタンのためだけに使う。React やブラウザに依存しないので、node のテストで確かめる。
//
//   ?sheet=<name>   下の層。C1（入力は post、プレビューは post-preview）・D1〜D3
//   ?drop=<id>      その上。B2〜B4
//   ?confirm=<name> いちばん上。削除の確認などのモーダル

export const SHEETS = [
  "post",
  "post-preview",
  "mine",
  "picked",
  "settings",
] as const;
export type SheetName = (typeof SHEETS)[number];

// delete：削除の確認（D1）。place：長押しの代わりに、Drop を置く前に確かめる（C1）。
// nickname：ニックネームを変える（D3）。delete-account：アカウント削除の確かめ（D3）。
// report：通報のシート（B4 の上。FE-19）。
export const CONFIRMS = [
  "delete",
  "place",
  "nickname",
  "delete-account",
  "report",
] as const;
export type ConfirmName = (typeof CONFIRMS)[number];

// 下から上の順。上の層は下の層より手前に出る。
export const LAYERS = ["sheet", "drop", "confirm"] as const;
export type Layer = (typeof LAYERS)[number];

export type Overlay = {
  sheet: SheetName | null;
  dropId: string | null;
  confirm: ConfirmName | null;
};

// Drop の ID は uuid（docs/db.md）。
const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

export function isDropId(value: string): boolean {
  return UUID.test(value);
}

function pick<T extends string>(
  values: readonly T[],
  value: string | null,
): T | null {
  return values.find((v) => v === value) ?? null;
}

// 知らない値や形の合わない値は、なかったものとして扱う。
export function parseOverlay(search: string | URLSearchParams): Overlay {
  const params = new URLSearchParams(search);
  const dropId = params.get("drop");
  return {
    sheet: pick(SHEETS, params.get("sheet")),
    dropId: dropId !== null && isDropId(dropId) ? dropId.toLowerCase() : null,
    confirm: pick(CONFIRMS, params.get("confirm")),
  };
}

function hasLayer(overlay: Overlay, layer: Layer): boolean {
  if (layer === "sheet") return overlay.sheet !== null;
  if (layer === "drop") return overlay.dropId !== null;
  return overlay.confirm !== null;
}

// その層より上（その層を含む）が 1 つでも開いているか。
export function hasLayerOrAbove(overlay: Overlay, layer: Layer): boolean {
  return LAYERS.slice(LAYERS.indexOf(layer)).some((l) => hasLayer(overlay, l));
}

export type OpenChange =
  | { layer: "sheet"; value: SheetName }
  | { layer: "drop"; value: string }
  | { layer: "confirm"; value: ConfirmName };

function toSearch(params: URLSearchParams): string {
  const s = params.toString();
  return s === "" ? "" : `?${s}`;
}

// 層を開いたあとのクエリ。開いた層より上は閉じる。ほかのクエリは残す。
// Drop の ID は parseOverlay と同じく小文字にそろえる。
export function openInSearch(search: string, change: OpenChange): string {
  const params = new URLSearchParams(search);
  for (const layer of LAYERS.slice(LAYERS.indexOf(change.layer) + 1)) {
    params.delete(layer);
  }
  params.set(
    change.layer,
    change.layer === "drop" ? change.value.toLowerCase() : change.value,
  );
  return toSearch(params);
}

// 層を閉じたあとのクエリ。閉じた層より上も閉じる。ほかのクエリは残す。
// 2 つのクエリが同じ画面を表すか。
export function sameOverlay(a: string, b: string): boolean {
  const x = parseOverlay(a);
  const y = parseOverlay(b);
  return (
    x.sheet === y.sheet && x.dropId === y.dropId && x.confirm === y.confirm
  );
}

export function closeInSearch(search: string, layer: Layer): string {
  const params = new URLSearchParams(search);
  for (const l of LAYERS.slice(LAYERS.indexOf(layer))) params.delete(l);
  return toSearch(params);
}

export type ClosePlan =
  // 何もしない（すでに閉じている）
  | { kind: "none" }
  // 履歴を steps だけ戻る（戻るボタンと同じ動き）
  | { kind: "back"; steps: number }
  // 履歴を steps だけ戻ってから（0 なら戻らずに）、いまの履歴のクエリを search に置き換える
  | { kind: "replace"; steps: number; search: string };

// 層を閉じる方法を決める。
// previous は、アプリが積んだ履歴より下にある履歴のクエリ（古い順）。
// - 下の履歴に、その層より上がすべて閉じたものがあれば、そこまで戻る。
//   履歴を増やさず、戻るボタンで同じ画面が繰り返し出ないようにするため。
// - なければ（リロードや URL を直接開いたときなど）、いちばん古い履歴まで戻ってクエリを置き換える。
//   アプリの外に戻ってしまわないよう、それより前には戻らない。
export function planClose(
  current: string,
  previous: readonly string[],
  layer: Layer,
): ClosePlan {
  if (!hasLayerOrAbove(parseOverlay(current), layer)) return { kind: "none" };

  for (let i = previous.length - 1; i >= 0; i--) {
    if (!hasLayerOrAbove(parseOverlay(previous[i]), layer)) {
      return { kind: "back", steps: previous.length - i };
    }
  }
  const base = previous[0] ?? current;
  return {
    kind: "replace",
    steps: previous.length,
    search: closeInSearch(base, layer),
  };
}
