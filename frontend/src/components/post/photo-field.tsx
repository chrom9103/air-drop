"use client";

import {
  type ChangeEvent,
  useCallback,
  useRef,
  useState,
  useSyncExternalStore,
} from "react";
import { CameraErrorIcon, CameraIcon } from "@/components/ui/icons";
import { postDraft } from "@/lib/post/draft";
import { compressImage, type DraftImage } from "@/lib/post/image";

// 写真を縮めている途中か、読み込めなかったか。写真そのものは下書き（lib/post/draft.ts）に持つ。
export type PhotoStatus = "idle" | "compressing" | "error";

export type PhotoPicker = {
  status: PhotoStatus;
  select: (file: File) => void;
  remove: () => void;
};

function getServerGeneration(): number {
  return 0;
}

// 選んだ写真を縮めて下書きに入れる（lib/post/image.ts）。
// 読み込めない・縮めても上限（1MB）を超えるときは、写真を付けない状態に戻す（デザインキャンバス「C1 バリデーション一覧」）。
// 縮めている途中に別の写真を選んだり外したりしたら、前の結果は使わない。
// 縮めている途中に下書きが消されたら（投稿の成功、401 でログインへ戻すとき）、結果を下書きに入れない
// （前の人の写真を、次にログインした人に見せないため）。表示（縮めている・読み込めない）も、消されたら元に戻す。
export function usePhotoPicker(): PhotoPicker {
  // 状態は、それを決めたときの下書きの世代（clear した回数）と一緒に持つ。世代が変わったら idle とみなす。
  const [state, setState] = useState<{
    status: PhotoStatus;
    generation: number;
  }>(() => ({ status: "idle", generation: postDraft.getGeneration() }));
  const generation = useSyncExternalStore(
    postDraft.subscribe,
    postDraft.getGeneration,
    getServerGeneration,
  );
  const requestRef = useRef(0);
  const status = state.generation === generation ? state.status : "idle";

  const select = useCallback(async (file: File) => {
    const request = ++requestRef.current;
    const since = postDraft.getGeneration();
    setState({ status: "compressing", generation: since });
    const image = await compressImage(file);
    if (request !== requestRef.current) {
      if (image) URL.revokeObjectURL(image.url);
      return;
    }
    if (!postDraft.updateImageSince(since, image)) return;
    setState({ status: image ? "idle" : "error", generation: since });
  }, []);

  const remove = useCallback(() => {
    requestRef.current++;
    postDraft.update({ image: null });
    setState({ status: "idle", generation: postDraft.getGeneration() });
  }, []);

  return {
    status,
    select: (file) => void select(file),
    remove,
  };
}

type PhotoFieldProps = {
  image: DraftImage | null;
  picker: PhotoPicker;
};

// C1 の写真の欄（デザインキャンバス「C1 入力」「入力：写真・音声・位置の問題」）。
// 撮影と選択は 1 つの file input で行う（capture を付けないので、スマホでは撮るか選ぶかを選べる）。
// 録音のボタン（FE-13）は、2 列の残りの側に足す。
export function PhotoField({ image, picker }: PhotoFieldProps) {
  const inputRef = useRef<HTMLInputElement>(null);
  const { status } = picker;

  function pick() {
    inputRef.current?.click();
  }

  function handleChange(e: ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0];
    // 同じ写真をもう一度選んでも change が来るよう、空に戻す。
    e.target.value = "";
    if (file) picker.select(file);
  }

  return (
    <div className="flex flex-col gap-2.5">
      {status === "error" ? (
        <div className="grid grid-cols-[64px_minmax(0,1fr)] items-center gap-3">
          <div className="flex size-16 items-center justify-center rounded-[10px] border-2 border-error bg-error-bg text-error">
            <CameraErrorIcon size={22} />
          </div>
          <div className="flex min-w-0 flex-col gap-0.5">
            <p role="alert" className="m-0 text-[13px] font-bold text-error">
              写真を読み込めませんでした
            </p>
            <button
              type="button"
              onClick={pick}
              className="h-8 cursor-pointer self-start border-0 bg-transparent p-0 text-[13px] font-bold text-primary underline focus-visible:outline-2 focus-visible:outline-primary"
            >
              別の写真を選ぶ
            </button>
          </div>
        </div>
      ) : (
        <>
          {status === "compressing" ? (
            <div
              role="status"
              className="flex size-16 items-center justify-center rounded-[10px] bg-placeholder text-[11px] text-ink-sub"
            >
              準備中…
            </div>
          ) : (
            image && (
              <div className="relative size-16">
                {/* 縮めた写真の object URL なので、next/image の最適化は使わない。 */}
                {/* eslint-disable-next-line @next/next/no-img-element */}
                <img
                  src={image.url}
                  alt="添える写真"
                  className="size-16 rounded-[10px] bg-placeholder object-cover"
                />
                <button
                  type="button"
                  aria-label="写真を外す"
                  onClick={picker.remove}
                  className="absolute -top-2.5 -right-2.5 flex size-8 cursor-pointer items-center justify-center border-0 bg-transparent p-0 focus-visible:outline-2 focus-visible:outline-primary"
                >
                  <span className="flex size-[22px] items-center justify-center rounded-full bg-ink text-white">
                    <svg
                      width="10"
                      height="10"
                      viewBox="0 0 24 24"
                      aria-hidden="true"
                      fill="none"
                      stroke="currentColor"
                      strokeWidth={3}
                      strokeLinecap="round"
                    >
                      <path d="M6 6l12 12M18 6L6 18" />
                    </svg>
                  </span>
                </button>
              </div>
            )
          )}
          <div className="grid grid-cols-2 gap-2.5">
            <button
              type="button"
              onClick={pick}
              disabled={status === "compressing"}
              className="flex h-11 cursor-pointer items-center justify-center gap-1.5 rounded-full border border-line bg-white text-sm font-medium text-ink focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary disabled:cursor-default disabled:opacity-40"
            >
              <CameraIcon size={18} />
              {image ? "写真を変える" : "写真を撮る・選ぶ"}
            </button>
          </div>
        </>
      )}
      <input
        ref={inputRef}
        type="file"
        accept="image/*"
        onChange={handleChange}
        tabIndex={-1}
        aria-hidden="true"
        className="sr-only"
      />
    </div>
  );
}
