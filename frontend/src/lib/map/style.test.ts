import { describe, expect, it } from "vitest";
import { buildMapStyle, MAP_STYLE_NAME, type MapStyle } from "./style";

const POSITRON_LABEL = [
  "case",
  ["has", "name:nonlatin"],
  ["concat", ["get", "name:latin"], "\n", ["get", "name:nonlatin"]],
  ["coalesce", ["get", "name_en"], ["get", "name"]],
];

function baseStyle(): MapStyle {
  return {
    version: 8,
    sources: { openmaptiles: { type: "vector", url: "https://example.test" } },
    layers: [
      {
        id: "background",
        type: "background",
        paint: { "background-color": "rgb(242,243,240)" },
      },
      {
        id: "label_city",
        type: "symbol",
        layout: { "text-field": POSITRON_LABEL, "text-size": 12 },
      },
      {
        id: "highway-shield-non-us",
        type: "symbol",
        layout: { "text-field": ["to-string", ["get", "ref"]] },
      },
    ],
  };
}

describe("buildMapStyle", () => {
  it("地名を日本語（name:ja、なければ name）にする", () => {
    const style = buildMapStyle(baseStyle());
    expect(style.layers[1].layout).toEqual({
      "text-field": ["coalesce", ["get", "name:ja"], ["get", "name"]],
      "text-size": 12,
    });
  });

  it("地名でない文字（道路番号）と、文字でないレイヤーは変えない", () => {
    const base = baseStyle();
    const style = buildMapStyle(base);
    expect(style.layers[0]).toEqual(base.layers[0]);
    expect(style.layers[2]).toEqual(base.layers[2]);
  });

  it("レイヤーの順番とレイヤー以外の値を保ち、name を付ける", () => {
    const base = baseStyle();
    const style = buildMapStyle(base);
    expect(style.layers.map((l) => l.id)).toEqual(base.layers.map((l) => l.id));
    expect(style.sources).toEqual(base.sources);
    expect(style.name).toBe(MAP_STYLE_NAME);
  });

  it("元のスタイルを書き換えない", () => {
    const base = baseStyle();
    buildMapStyle(base);
    expect(base.layers[1].layout?.["text-field"]).toEqual(POSITRON_LABEL);
    expect(base.name).toBeUndefined();
  });
});

describe("buildMapStyle の filter の上書き", () => {
  // Positron の highway-shield-non-us の filter。
  const GEOMETRY = [
    "match",
    ["geometry-type"],
    ["LineString", "MultiLineString"],
    true,
    false,
  ];
  const SHIELD_FILTER = ["all", ["<=", ["get", "ref_length"], 6], GEOMETRY];

  function styleWithFilter(filter: unknown): MapStyle {
    return { layers: [{ id: "shield", type: "symbol", filter }] };
  }

  it("数の比較の前に、値があるかの確認（has）を入れる", () => {
    const style = buildMapStyle(styleWithFilter(SHIELD_FILTER));
    expect(style.layers[0].filter).toEqual([
      "all",
      ["has", "ref_length"],
      ["<=", ["get", "ref_length"], 6],
      GEOMETRY,
    ]);
  });

  it("前に同じ確認があれば、重ねて入れない", () => {
    const filter = [
      "all",
      ["has", "ref_length"],
      ["<=", ["get", "ref_length"], 6],
      [">", ["get", "ref_length"], 0],
    ];
    const style = buildMapStyle(styleWithFilter(filter));
    expect(style.layers[0].filter).toEqual(filter);
  });

  it("前に数であることの確認（typeof）があれば、入れない", () => {
    const filter = [
      "all",
      ["==", ["typeof", ["get", "admin_level"]], "number"],
      [">=", ["get", "admin_level"], 3],
    ];
    const style = buildMapStyle(styleWithFilter(filter));
    expect(style.layers[0].filter).toEqual(filter);
  });

  it.each([
    ["all でない filter", ["<=", ["get", "ref_length"], 6]],
    ["数の比較がない", ["all", GEOMETRY]],
    ["get でない値との比較", ["all", ["<=", ["zoom"], 6]]],
    ["数でない値との比較", ["all", ["<=", ["get", "rank"], ["get", "max"]]]],
  ])("変えない（%s）", (_, filter) => {
    const style = buildMapStyle(styleWithFilter(filter));
    expect(style.layers[0].filter).toEqual(filter);
  });

  it("元の filter を書き換えない", () => {
    const filter = structuredClone(SHIELD_FILTER);
    buildMapStyle(styleWithFilter(filter));
    expect(filter).toEqual(SHIELD_FILTER);
  });
});
