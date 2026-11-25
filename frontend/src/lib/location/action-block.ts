// 置く・拾うができない理由を、送る前にフロントで判定する（docs/pages/states.md「APIを呼ぶ前にフロントでも判定し」）。
// 最終的な判定はサーバーが行う（422）。ここでは、操作できない理由を先に示すためだけに使う。
// React やブラウザに依存しないので、node のテストで確かめる。
// 位置は個人情報なので、console や localStorage に出さない（docs/logging-and-errors.md）。
// 置く（C1、FE-11）と拾う（B3、FE-09）で使う。O2 には FE-18 で広げる予定。

import type { GeolocationState } from "@/lib/geolocation/state";
import type { CampusBoundary } from "@/lib/map/campus";
import { displayedPosition, isInsideCampus } from "@/lib/map/location";

export type ActionBlock =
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

export type ActionBlockInput = {
  geo: GeolocationState;
  // キャンパスの境界。読めていなければ null（キャンパスの判定はサーバーに任せる）。
  campus: CampusBoundary | null;
  online: boolean;
  maxAccuracyM: number;
};

// できない理由を 1 つ返す。できれば null。
// 位置がなければ何もできないので先に見て、次に通信、最後に位置の中身（誤差、キャンパスの範囲）を見る。
// 使う位置は、地図に出している位置（displayedPosition）。送るときも同じ位置を使う。
export function actionBlock({
  geo,
  campus,
  online,
  maxAccuracyM,
}: ActionBlockInput): ActionBlock | null {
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

// どの操作の理由か。文言の動詞を変える。
export type BlockedAction = "place" | "catch";

const ABLE: Record<BlockedAction, string> = {
  place: "落とせる",
  catch: "拾える",
};

// 帯に出す文言（案）。title は states.md・api/README.md の文言、hint はどうすればできるようになるか。
// 置くときの入力の段階では、hint の前に「書くことはできます。」を添える（placeInputMessage）。
export function actionBlockMessage(
  block: ActionBlock,
  action: BlockedAction,
): { title: string; hint: string } {
  const able = `${ABLE[action]}ようになります`;
  switch (block.kind) {
    case "denied":
      return {
        title: "位置情報が許可されていません",
        hint: `ブラウザの設定から位置情報を許可すると、${able}`,
      };
    case "unsupported":
      return {
        title: "このブラウザでは位置情報を使えません",
        hint: `位置情報を使えるブラウザで開くと、${able}`,
      };
    case "no_position":
      return {
        title: "現在地を探しています",
        hint: `現在地がわかると、${able}`,
      };
    case "offline":
      return {
        title: "オフラインです",
        hint: `つながると、${able}`,
      };
    case "low_accuracy":
      return {
        title: `位置がはっきりしません（誤差 ${block.accuracyM}m）`,
        hint: `窓際か屋外に出ると、${able}`,
      };
    case "out_of_campus":
      return {
        title: "相模原キャンパスの中で使えます",
        hint: `キャンパスの中に入ると、${able}`,
      };
  }
}

// 置くときの入力の段階（C1）の帯の本文。書くことは止めないことを先に伝える。
export function placeInputMessage(block: ActionBlock): {
  title: string;
  body: string;
} {
  const { title, hint } = actionBlockMessage(block, "place");
  return { title, body: `書くことはできます。${hint}` };
}
