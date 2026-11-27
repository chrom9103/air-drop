"use client";

import { useMapContext } from "@/components/map/map-context";
import { useGeolocation } from "@/hooks/use-geolocation";
import { type DropListSource, useDropList } from "@/hooks/use-drop-list";
import { useListSort } from "@/hooks/use-list-sort";
import { useNow } from "@/hooks/use-now";
import { useOnline } from "@/hooks/use-online";
import { useTimedMessage } from "@/hooks/use-timed-message";
import type { DropListItem } from "@/lib/api/generated/models";
import { visibleItems } from "@/lib/drop/list";
import { type ListBand, listBand } from "@/lib/drop/list-band";
import { LIST_NOTICE_MS, LIST_TICK_MS } from "@/lib/drop/list-config";
import type { GeoPosition } from "@/lib/geolocation/state";
import { type ActionBlock, actionBlock } from "@/lib/location/action-block";
import { MAX_ACCURACY_M } from "@/lib/location/config";
import { displayedPosition } from "@/lib/map/location";

type Options = {
  // 上に B4（?drop=<id>）が重なっているか。
  covered: boolean;
  onLoginRequired: () => void;
  onOnboardingRequired: () => void;
};

export type ListView = {
  online: boolean;
  now: number;
  // 地図に出している位置。なければ null。
  position: GeoPosition | null;
  // 位置の問題（O2 ボタンに渡す）。
  block: ActionBlock | null;
  drops: ReturnType<typeof useDropList>;
  sorting: ReturnType<typeof useListSort>;
  // 画面に出す行（寿命が尽きたものを除き、並び順に合わせたもの）。一度も読めていなければ null。
  items: DropListItem[] | null;
  // 一覧の上の帯。
  band: ListBand | null;
  // 知らせ（「このDropは空気に溶けました」）。
  notice: string | null;
};

// 一覧（D1・D2）の中身の部品で共通に使う状態をまとめる。どちらの一覧かは source で決める。
// 位置・オンラインか・いまの時刻（1 分ごと）を読み、一覧を読み（useDropList）、並べ（useListSort）、帯を決める（listBand）。
export function useListView(
  source: DropListSource,
  { covered, onLoginRequired, onOnboardingRequired }: Options,
): ListView {
  const geo = useGeolocation(true);
  const online = useOnline();
  const { campus } = useMapContext();
  const now = useNow(LIST_TICK_MS);
  const position = displayedPosition(geo);
  const block = actionBlock({
    geo,
    campus,
    online,
    maxAccuracyM: MAX_ACCURACY_M,
  });

  const [notice, showNotice] = useTimedMessage(LIST_NOTICE_MS);
  const drops = useDropList(source, {
    covered,
    position,
    online,
    onLoginRequired,
    onOnboardingRequired,
    onGone: showNotice,
  });
  const { state } = drops;
  const sorting = useListSort(
    state.items && visibleItems(state.items, now),
    position,
  );
  const items = sorting.items;

  return {
    online,
    now,
    position,
    block,
    drops,
    sorting,
    items,
    band: listBand({
      online,
      failed: state.failed,
      loadedAt: state.loadedAt,
      // 行がないときは、位置の問題の帯を出さない。
      block: items && items.length > 0 ? block : null,
      now,
    }),
    notice,
  };
}
