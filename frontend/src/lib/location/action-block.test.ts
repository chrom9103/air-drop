import { describe, expect, it } from "vitest";
import type { GeoPosition, GeolocationState } from "@/lib/geolocation/state";
import type { CampusBoundary } from "@/lib/map/campus";
import {
  actionBlock,
  actionBlockMessage,
  type ActionBlockInput,
  placeInputMessage,
} from "./action-block";

// 座標はダミー値だけを使う。キャンパスは (0,0)〜(1,1) の正方形とする。
const campus: CampusBoundary = {
  type: "MultiPolygon",
  coordinates: [
    [
      [
        [0, 0],
        [1, 0],
        [1, 1],
        [0, 1],
        [0, 0],
      ],
    ],
  ],
};

const inside: GeoPosition = {
  lat: 0.5,
  lng: 0.5,
  accuracyM: 10,
  timestamp: 1000,
  heading: null,
};

function input(overrides: Partial<ActionBlockInput> = {}): ActionBlockInput {
  return {
    geo: { status: "ready", position: inside },
    campus,
    online: true,
    maxAccuracyM: 50,
    ...overrides,
  };
}

describe("actionBlock", () => {
  it("キャンパスの中で、誤差が上限以内なら置ける", () => {
    expect(actionBlock(input())).toBeNull();
  });

  it("位置情報が拒否されていれば denied", () => {
    expect(
      actionBlock(input({ geo: { status: "error", reason: "denied" } })),
    ).toEqual({ kind: "denied" });
  });

  it("位置情報を使えなければ unsupported", () => {
    expect(actionBlock(input({ geo: { status: "unsupported" } }))).toEqual({
      kind: "unsupported",
    });
  });

  it.each<GeolocationState>([
    { status: "idle" },
    { status: "locating" },
    { status: "error", reason: "timeout" },
  ])("位置がなければ no_position（%j）", (geo) => {
    expect(actionBlock(input({ geo }))).toEqual({ kind: "no_position" });
  });

  it("測位に失敗しても、直前の位置があればそれで判定する（地図と同じ位置）", () => {
    expect(
      actionBlock(
        input({
          geo: { status: "error", reason: "timeout", lastPosition: inside },
        }),
      ),
    ).toBeNull();
  });

  it("位置がないときは、オフラインより位置の理由を先に出す", () => {
    expect(
      actionBlock(input({ geo: { status: "locating" }, online: false })),
    ).toEqual({ kind: "no_position" });
  });

  it("オフラインなら offline。誤差やキャンパスより先に出す", () => {
    expect(
      actionBlock(
        input({
          online: false,
          geo: {
            status: "ready",
            position: { ...inside, lat: 5, accuracyM: 100 },
          },
        }),
      ),
    ).toEqual({ kind: "offline" });
  });

  it("誤差が上限を超えれば low_accuracy。誤差は切り上げる", () => {
    expect(
      actionBlock(
        input({
          geo: { status: "ready", position: { ...inside, accuracyM: 70.2 } },
        }),
      ),
    ).toEqual({ kind: "low_accuracy", accuracyM: 71 });
  });

  it("誤差が上限ちょうどなら置ける", () => {
    expect(
      actionBlock(
        input({
          geo: { status: "ready", position: { ...inside, accuracyM: 50 } },
        }),
      ),
    ).toBeNull();
  });

  it("キャンパスの外なら out_of_campus", () => {
    expect(
      actionBlock(
        input({ geo: { status: "ready", position: { ...inside, lat: 5 } } }),
      ),
    ).toEqual({ kind: "out_of_campus" });
  });

  it("境界を読めていなければ、キャンパスの判定はしない", () => {
    expect(
      actionBlock(
        input({
          campus: null,
          geo: { status: "ready", position: { ...inside, lat: 5 } },
        }),
      ),
    ).toBeNull();
  });
});

describe("actionBlockMessage", () => {
  it("誤差の数を見出しに入れ、どうすれば落とせるかを添える", () => {
    expect(
      actionBlockMessage({ kind: "low_accuracy", accuracyM: 70 }, "place"),
    ).toEqual({
      title: "位置がはっきりしません（誤差 70m）",
      hint: "窓際か屋外に出ると、落とせるようになります",
    });
  });

  it("拾うときは、動詞を「拾える」にする", () => {
    expect(actionBlockMessage({ kind: "offline" }, "catch").hint).toBe(
      "つながると、拾えるようになります",
    );
  });

  it("置くときの入力の段階では、書けることを先に伝える", () => {
    expect(
      placeInputMessage({ kind: "low_accuracy", accuracyM: 70 }).body,
    ).toBe("書くことはできます。窓際か屋外に出ると、落とせるようになります");
  });

  it("キャンパスの外は、states.md の文言を見出しにする", () => {
    expect(actionBlockMessage({ kind: "out_of_campus" }, "catch").title).toBe(
      "相模原キャンパスの中で使えます",
    );
  });
});
