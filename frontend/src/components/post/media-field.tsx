"use client";

import type { DraftAudio } from "@/lib/post/audio";
import type { DraftImage } from "@/lib/post/image";
import {
  type AudioRecorder,
  AudioButton,
  AudioNotice,
  AudioPreview,
} from "./audio-field";
import {
  PhotoButton,
  PhotoError,
  PhotoPreview,
  type PhotoPicker,
  usePhotoInput,
} from "./photo-field";

type MediaFieldProps = {
  image: DraftImage | null;
  audio: DraftAudio | null;
  picker: PhotoPicker;
  recorder: AudioRecorder;
};

// C1 の写真・音声の欄（デザインキャンバス「C1 入力」「入力：写真・音声・位置の問題」）。
// 上に読み込めなかった・録音できない理由、その下に添える写真と音声を横に並べ、いちばん下に 2 列のボタンを置く。
// 写真を読み込めなかったときは写真のボタンを、録音できないときは録音のボタンを出さない（理由の行に導線がある）。
export function MediaField({
  image,
  audio,
  picker,
  recorder,
}: MediaFieldProps) {
  const photoInput = usePhotoInput(picker);
  const photoError = picker.status === "error";

  return (
    <div className="flex flex-col gap-2.5">
      {photoError && <PhotoError onPick={photoInput.pick} />}
      <AudioNotice recorder={recorder} />
      <div className="flex flex-wrap items-center gap-2.5 empty:hidden">
        {!photoError && <PhotoPreview image={image} picker={picker} />}
        <AudioPreview audio={audio} recorder={recorder} />
      </div>
      <div className="grid grid-cols-2 gap-2.5 empty:hidden">
        {!photoError && (
          <PhotoButton
            hasImage={image !== null}
            picker={picker}
            onPick={photoInput.pick}
          />
        )}
        <AudioButton hasAudio={audio !== null} recorder={recorder} />
      </div>
      {photoInput.input}
    </div>
  );
}
