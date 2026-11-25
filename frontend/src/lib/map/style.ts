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
export function buildMapStyle(base: MapStyle): MapStyle {
  return {
    ...base,
    name: MAP_STYLE_NAME,
    layers: base.layers.map(toJapaneseLabel),
  };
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
