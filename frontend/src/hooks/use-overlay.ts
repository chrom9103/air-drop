"use client";

import { useSearchParams } from "next/navigation";
import { useEffect, useMemo } from "react";
import { createOverlayNavigator } from "@/lib/overlay/history";
import {
  type ConfirmName,
  type Layer,
  type Overlay,
  parseOverlay,
  type SheetName,
} from "@/lib/overlay/query";

function navigator() {
  return createOverlayNavigator({
    history: window.history,
    location: window.location,
    onceAfterPop: (callback) =>
      window.addEventListener("popstate", () => callback(), { once: true }),
  });
}

// 読み込みのたびに 1 回だけ、モーダルを閉じる。
let confirmClearedOnLoad = false;

export type OverlayControls = Overlay & {
  openSheet: (name: SheetName) => void;
  openDrop: (id: string) => void;
  openConfirm: (name: ConfirmName) => void;
  // その層と、それより上を閉じる。戻るボタンと同じく履歴を戻る。
  close: (layer: Layer) => void;
  // すべて閉じて地図に戻る。
  closeAll: () => void;
};

// 地図の上に重ねるシート・モーダルの開閉を、クエリと履歴で扱う（docs/pages/index.md）。
// 開くと履歴を積むので、Android の戻るボタンやスワイプで上の層から 1 つずつ閉じる。
// useSearchParams を使うので、呼び出し側を <Suspense> で包む。
export function useOverlay(): OverlayControls {
  const params = useSearchParams();
  const search = params.toString();
  const overlay = useMemo(() => parseOverlay(search), [search]);

  // リロードや URL を直接開いたときに、削除の確認などが不意に出ないようにする。
  useEffect(() => {
    if (confirmClearedOnLoad) return;
    confirmClearedOnLoad = true;
    if (overlay.confirm !== null) navigator().close("confirm");
  }, [overlay.confirm]);

  return {
    ...overlay,
    // 閉じ終わるまでの最初の描画でも、モーダルを出さない。
    confirm: confirmClearedOnLoad ? overlay.confirm : null,
    openSheet: (name) => navigator().open({ layer: "sheet", value: name }),
    openDrop: (id) => navigator().open({ layer: "drop", value: id }),
    openConfirm: (name) => navigator().open({ layer: "confirm", value: name }),
    close: (layer) => navigator().close(layer),
    closeAll: () => navigator().close("sheet"),
  };
}
