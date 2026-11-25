"use client";

import { PostSheet } from "@/components/post/post-sheet";
import { Fab } from "@/components/ui/fab";
import { useOverlay } from "@/hooks/use-overlay";

type Props = {
  // 401 unauthorized が返ったら呼ぶ（A2 のログインへ戻す）。
  onLoginRequired: () => void;
};

// 地図の上に重ねる部品。開閉はクエリと履歴で扱う（useOverlay）。
// useOverlay が useSearchParams を使うので、呼び出し側で <Suspense> に包む。
export function MapOverlays({ onLoginRequired }: Props) {
  const overlay = useOverlay();
  const posting = overlay.sheet === "post";

  return (
    <>
      {/* 投稿ボタン（visual-design.md 2.5）。右下、端から 16px。C1 を開いている間は隠す。 */}
      {!posting && (
        <Fab
          aria-label="Dropを置く"
          onClick={() => overlay.openSheet("post")}
          className="fixed right-4 bottom-[max(16px,env(safe-area-inset-bottom))]"
        />
      )}
      <PostSheet
        open={posting}
        onClose={() => overlay.close("sheet")}
        onLoginRequired={onLoginRequired}
      />
    </>
  );
}
