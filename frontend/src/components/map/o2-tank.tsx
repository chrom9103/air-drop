"use client";

import { useState } from "react";
import { joinClassNames } from "@/components/ui/class-names";
import { useNow } from "@/hooks/use-now";
import { type O2Tank, TANK_TICK_MS, tankLevel } from "@/lib/me/tank";

type Props = {
  tank: O2Tank;
  className?: string;
};

// O2 タンク（visual-design.md §4、デザインキャンバス「地図上の印・光の粒・O2タンク」）。
// 白い台（64×100px、角丸 20px）に、縦長のカプセル（内側 28×62px）と「O2」の文字を縦に並べる。
// 残量の数字は出さず、水位だけで見せる（requirements.md 3.2）。満タンになったら台のまわりを光らせる。
// タップしても何も起こらない（どの仕様書にも動きの定めがないため）。ボタンにはせず、画像として読ませる。
// 台は地図の上の DOM なので、タップが地図（光の粒）に届くこともない。
export function O2TankGauge({ tank, className }: Props) {
  const now = useNow(TANK_TICK_MS);
  const level = tankLevel(tank, now);
  const full = level >= 1;

  // 水位が上がるときだけ、なめらかに動かす。送った直後（下がるとき）はすぐ空にする。
  // 前の水位は、props が変わったときに描画の中で状態を直す書き方で覚える（effect を挟まない）。
  const [shown, setShown] = useState({ level, rising: false });
  if (shown.level !== level) {
    setShown({ level, rising: level > shown.level });
  }

  return (
    <div
      role="img"
      aria-label={
        full ? "O2タンク：満タン。O2を送れます" : "O2タンク：O2を貯めています"
      }
      className={joinClassNames(
        "flex h-[100px] w-16 flex-col items-center gap-1.5 rounded-panel border border-line bg-white pt-2.5 pb-2",
        "transition-shadow duration-600 motion-reduce:transition-none",
        full ? "shadow-tank-glow" : "shadow-float",
        className,
      )}
    >
      <div className="relative h-[62px] w-7 overflow-hidden rounded-[14px] border-2 border-primary bg-tank-empty">
        <div
          className={joinClassNames(
            "absolute inset-x-0 bottom-0 bg-drop opacity-75",
            shown.rising &&
              "transition-[height] duration-600 ease-out motion-reduce:transition-none",
          )}
          style={{ height: `${level * 100}%` }}
        />
      </div>
      <span className="text-[11px] leading-none font-bold tracking-[0.04em] text-ink">
        O2
      </span>
    </div>
  );
}
