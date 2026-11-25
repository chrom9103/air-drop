// 地図のスタイル（OpenFreeMap の Positron）に当てる上書き（FE-06、docs/design/visual-design.md）。
// scripts/generate-map-style.mts が Positron を取ってきてこの関数を当て、public/map/style.json に書き出す。
// スクリプトから Node で直接読み込むので、パスの別名（@/...）を使わず、ほかのファイルも読み込まない。

// 元にするスタイル。URL の中身は OpenFreeMap 側で変わるので、生成し直したら差分を確かめる。
export const POSITRON_STYLE_URL =
  "https://tiles.openfreemap.org/styles/positron";

// 書き出したスタイルの name。
export const MAP_STYLE_NAME =
  "AirDrop（OpenFreeMap Positron をもとにした地図）";

// 日本語の地名。name:ja がなければ name（現地の表記）を使う。
const JAPANESE_NAME = ["coalesce", ["get", "name:ja"], ["get", "name"]];

type Layer = {
  id: string;
  type: string;
  layout?: Record<string, unknown>;
  [key: string]: unknown;
};

export type MapStyle = {
  layers: Layer[];
  [key: string]: unknown;
};

// 元のスタイルに上書きを当てた、新しいスタイルを返す。元のスタイルは変えない。
// 上書きは次のものだけ（色は上書きしない）。
// - 地名：Positron はローマ字と現地の表記を並べるので、日本語だけにする。
// - 数の比較の前に、値があるかを確かめる：見た目は変えず、console の警告だけをなくす。
export function buildMapStyle(base: MapStyle): MapStyle {
  return {
    ...base,
    name: MAP_STYLE_NAME,
    layers: base.layers.map((layer) =>
      guardNumericComparisons(toJapaneseLabel(layer)),
    ),
  };
}

const NUMERIC_COMPARISONS = new Set(["<", "<=", ">", ">="]);

// Positron の道路番号の看板（highway-shield-non-us など）は、filter の "all" の中で
// ["<=", ["get", "ref_length"], 6] と比べる。番号のない道では ["get", "ref_length"] が null になり、
// MapLibre が「number を期待したが null だった」とタイルごとに警告する（結果は false で、看板は出ない）。
// "all" は先頭から評価して false が出たところで止まるので、比較の前に ["has", キー] を入れ、
// 値がない道では比較まで進まないようにする。値がない道で false になるのは元と同じなので、見た目は変わらない。
function guardNumericComparisons(layer: Layer): Layer {
  const filter = layer.filter;
  if (!Array.isArray(filter) || filter[0] !== "all") return layer;

  const args = filter.slice(1);
  const guarded: unknown[] = [];
  for (const arg of args) {
    const key = numericComparisonKey(arg);
    if (key !== null && !guarded.some((g) => isHas(g, key))) {
      guarded.push(["has", key]);
    }
    guarded.push(arg);
  }
  if (guarded.length === args.length) return layer;
  return { ...layer, filter: ["all", ...guarded] };
}

// ["<=", ["get", キー], 数] の形なら、そのキーを返す。
function numericComparisonKey(value: unknown): string | null {
  if (!Array.isArray(value) || value.length !== 3) return null;
  const [op, left, right] = value;
  if (typeof op !== "string" || !NUMERIC_COMPARISONS.has(op)) return null;
  if (typeof right !== "number") return null;
  if (!Array.isArray(left) || left.length !== 2 || left[0] !== "get") {
    return null;
  }
  return typeof left[1] === "string" ? left[1] : null;
}

// 値があるかの確認。["has", キー] か、["==", ["typeof", ["get", キー]], "number"]（数であることの確認）。
function isHas(value: unknown, key: string): boolean {
  if (!Array.isArray(value)) return false;
  if (value[0] === "has" && value[1] === key) return true;
  const [op, left, right] = value;
  return (
    op === "==" &&
    right === "number" &&
    Array.isArray(left) &&
    left[0] === "typeof" &&
    Array.isArray(left[1]) &&
    left[1][0] === "get" &&
    left[1][1] === key
  );
}

// 地名（name で始まる値）を出す文字のレイヤーだけを書き換える。
// 道路番号（ref）などの、地名でない文字はそのままにする。
function toJapaneseLabel(layer: Layer): Layer {
  const textField = layer.layout?.["text-field"];
  if (layer.type !== "symbol" || !readsName(textField)) return layer;
  return { ...layer, layout: { ...layer.layout, "text-field": JAPANESE_NAME } };
}

function readsName(value: unknown): boolean {
  if (!Array.isArray(value)) return false;
  if (
    value[0] === "get" &&
    typeof value[1] === "string" &&
    /^name([:_]|$)/.test(value[1])
  ) {
    return true;
  }
  return value.some(readsName);
}
