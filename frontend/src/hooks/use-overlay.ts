"use client";

import { useSearchParams } from "next/navigation";
import { useEffect, useMemo } from "react";
import {
  createOverlayNavigator,
  type OverlayNavigator,
} from "@/lib/overlay/history";
import {
  type ConfirmName,
  type Layer,
  type Overlay,
  parseOverlay,
  type SheetName,
} from "@/lib/overlay/query";

// 戻っている途中かどうかを共有するため、ページ全体で 1 つだけ作る。
let shared: OverlayNavigator | null = null;

function navigator(): OverlayNavigator {
  shared ??= createOverlayNavigator({
    history: window.history,
    location: window.location,
    onPop: (callback) => {
      window.addEventListener("popstate", callback);
      return () => window.removeEventListener("popstate", callback);
    },
  });
  return shared;
}

// 読み込みのたびに 1 回だけ、モーダルを閉じる。
// "pending": まだ。"scheduled": 閉じる予定。"done": 済んだ。
let confirmClearedOnLoad: "pending" | "scheduled" | "done" = "pending";

export type OverlayControls = Overlay & {
  openSheet: (name: SheetName) => void;
  openDrop: (id: string) => void;
  openConfirm: (name: ConfirmName) => void;
  // その層と、それより上を閉じる。戻るボタンと同じく履歴を戻る。
  close: (layer: Layer) => void;
  // 1 つ前のシートに戻る（C1 のプレビューから入力へ）。すぐ下の履歴がそれなら戻り、なければ置き換える。
  returnToSheet: (name: SheetName) => void;
  // すべて閉じて地図に戻る。
  closeAll: () => void;
  // シートを閉じてから、Drop（?drop=<id>）を開く。戻るボタンで地図に戻る（D2 の「地図で見る」）。
  closeSheetAndOpenDrop: (id: string) => void;
};

// 地図の上に重ねるシート・モーダルの開閉を、クエリと履歴で扱う（docs/pages/index.md）。
// 開くと履歴を積むので、Android の戻るボタンやスワイプで上の層から 1 つずつ閉じる。
// useSearchParams を使うので、呼び出し側を <Suspense> で包む。
// シート・モーダルは必ずこのフックから開閉する。router.push・router.replace・<Link> でクエリを変えると、
// Next.js が history.state を作り直して閉じ方の記録（airdropOverlay）が消え、戻るボタンで同じ画面がまた開く。
export function useOverlay(): OverlayControls {
  const params = useSearchParams();
  const search = params.toString();
  const overlay = useMemo(() => parseOverlay(search), [search]);

  // リロードや URL を直接開いたときに、削除の確認などが不意に出ないようにする。
  useEffect(() => {
    if (confirmClearedOnLoad !== "pending") return;
    confirmClearedOnLoad = "scheduled";
    // Next.js は history.replaceState を親（AppRouter）の effect で差し替える。
    // 子の effect はそれより先に走るので、差し替えが済んでから呼ぶ。
    // 差し替え前に呼ぶと、useSearchParams にモーダルが残る。
    setTimeout(() => {
      confirmClearedOnLoad = "done";
      navigator().dismissInPlace("confirm");
    }, 0);
  }, []);

  return {
    ...overlay,
    // 閉じ終わるまでは、モーダルを出さない。
    confirm: confirmClearedOnLoad === "done" ? overlay.confirm : null,
    openSheet: (name) => navigator().open({ layer: "sheet", value: name }),
    openDrop: (id) => navigator().open({ layer: "drop", value: id }),
    openConfirm: (name) => navigator().open({ layer: "confirm", value: name }),
    close: (layer) => navigator().close(layer),
    returnToSheet: (name) =>
      navigator().returnTo({ layer: "sheet", value: name }),
    closeAll: () => navigator().close("sheet"),
    closeSheetAndOpenDrop: (id) =>
      navigator().closeThenOpen("sheet", { layer: "drop", value: id }),
  };
}
