// Drop を置けない理由を、送る前にフロントで判定する（docs/pages/states.md「APIを呼ぶ前にフロントでも判定し」）。
// 最終的な判定はサーバーが行う（422）。ここでは、操作できない理由を先に示すためだけに使う。
// React やブラウザに依存しないので、node のテストで確かめる。
// 位置は個人情報なので、console や localStorage に出さない（docs/logging-and-errors.md）。
// FE-18 で、拾う・O2 にも広げる予定。

import type { GeolocationState } from "@/lib/geolocation/state";
import type { CampusBoundary } from "@/lib/map/campus";
import { displayedPosition, isInsideCampus } from "@/lib/map/location";

export type PlaceBlock =
  // 位置情報が拒否されている。
  | { kind: "denied" }
  // Geolocation API がない、または HTTPS でない。
  | { kind: "unsupported" }
  // 位置をまだ取れていない（探している途中、または取れず直前の位置もない）。
  | { kind: "no_position" }
  | { kind: "offline" }
  // 誤差が上限を超えている。accuracyM は画面に出す誤差（m、切り上げ）。
  | { kind: "low_accuracy"; accuracyM: number }
  | { kind: "out_of_campus" };

export type PlaceBlockInput = {
  geo: GeolocationState;
  // キャンパスの境界。読めていなければ null（キャンパスの判定はサーバーに任せる）。
  campus: CampusBoundary | null;
  online: boolean;
  maxAccuracyM: number;
};

// 置けない理由を 1 つ返す。置ければ null。
// 位置がなければ何もできないので先に見て、次に通信、最後に位置の中身（誤差、キャンパスの範囲）を見る。
// 使う位置は、地図に出している位置（displayedPosition）。送るときも同じ位置を使う。
export function placeBlock({
  geo,
  campus,
  online,
  maxAccuracyM,
}: PlaceBlockInput): PlaceBlock | null {
  if (geo.status === "error" && geo.reason === "denied") {
    return { kind: "denied" };
  }
  if (geo.status === "unsupported") return { kind: "unsupported" };
  const position = displayedPosition(geo);
  if (!position) return { kind: "no_position" };
  if (!online) return { kind: "offline" };
  if (position.accuracyM > maxAccuracyM) {
    return { kind: "low_accuracy", accuracyM: Math.ceil(position.accuracyM) };
  }
  if (campus && !isInsideCampus([position.lng, position.lat], campus)) {
    return { kind: "out_of_campus" };
  }
  return null;
}

// 帯に出す文言（案）。title は states.md・api/README.md の文言、hint はどうすれば落とせるか。
// 入力の段階では hint の前に「書くことはできます。」を添える（placeBlockInputMessage）。
export function placeBlockMessage(block: PlaceBlock): {
  title: string;
  hint: string;
} {
  switch (block.kind) {
    case "denied":
      return {
        title: "位置情報が許可されていません",
        hint: "ブラウザの設定から位置情報を許可すると、落とせるようになります",
      };
    case "unsupported":
      return {
        title: "このブラウザでは位置情報を使えません",
        hint: "位置情報を使えるブラウザで開くと、落とせるようになります",
      };
    case "no_position":
      return {
        title: "現在地を探しています",
        hint: "現在地がわかると、落とせるようになります",
      };
    case "offline":
      return {
        title: "オフラインです",
        hint: "つながると、落とせるようになります",
      };
    case "low_accuracy":
      return {
        title: `位置がはっきりしません（誤差 ${block.accuracyM}m）`,
        hint: "窓際か屋外に出ると、落とせるようになります",
      };
    case "out_of_campus":
      return {
        title: "相模原キャンパスの中で使えます",
        hint: "キャンパスの中に入ると、落とせるようになります",
      };
  }
}

// 入力の段階（C1）の帯の本文。書くことは止めないことを先に伝える。
export function placeBlockInputMessage(block: PlaceBlock): {
  title: string;
  body: string;
} {
  const { title, hint } = placeBlockMessage(block);
  return { title, body: `書くことはできます。${hint}` };
}
