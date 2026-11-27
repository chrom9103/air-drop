"use client";

import { useMapContext } from "@/components/map/map-context";
import { Button } from "@/components/ui/button";
import { pickedDropsSource } from "@/hooks/use-drop-list";
import { useListView } from "@/hooks/use-list-view";
import { getErrorMessage } from "@/lib/api/error-messages";
import type { DropListItem } from "@/lib/drop/list";
import { rowDistanceLabel } from "@/lib/drop/list-sort";
import { VIEW_ON_MAP_MIN_ZOOM, VIEW_ON_MAP_TOP_RATIO } from "@/lib/map/config";
import { viewOnMapCamera } from "@/lib/map/view-on-map";
import { ListBody } from "./list-body";
import { ListEmpty } from "./list-parts";
import { PickedRow } from "./picked-row";

type Props = {
  // 上に B4（?drop=<id>）が重なっているか。
  covered: boolean;
  // 行を押した。D2 の上に B4（?drop=<id>）を開く。
  onOpenDrop: (id: string) => void;
  // 「地図で見る」で、粒が地図にあった。一覧を閉じてから B4 を開く（戻るボタンで地図に戻る）。
  onShowOnMap: (id: string) => void;
  // 一覧を閉じる（空のときの「地図に戻る」、「地図で見る」で粒が地図になかったとき）。
  onClose: () => void;
  onLoginRequired: () => void;
  onOnboardingRequired: () => void;
  // 見られなくなった Drop の行を消した。message を知らせる。
  onGone: (message: string) => void;
};

// 拾った Drop（D2、docs/pages/lists.md、デザインキャンバス「D2 拾ったDrop」と「D1・D2 の正常系以外」）の中身。
// 一覧のシート（ListsSheet）の「拾ったDrop」タブを開いている間だけ付く。
// 読む・並べる・帯は useListView、中身の並びは ListBody、行は PickedRow。
// 拾った後に非表示になった・投稿者が消した Drop は API が返さないので、出さない。
// 離れていても中身を読める（B4）。O2 は 25m 以内のときだけ送れる。
export function PickedList({
  covered,
  onOpenDrop,
  onShowOnMap,
  onClose,
  onLoginRequired,
  onOnboardingRequired,
  onGone,
}: Props) {
  const view = useListView(pickedDropsSource, {
    covered,
    onLoginRequired,
    onOnboardingRequired,
    onGone,
  });
  const { drops, online, position, block } = view;
  const { map, markers } = useMapContext();

  // 「地図で見る」（デザインキャンバス「行の状態（正常系以外）」）。
  // 地図を粒（ぼかした位置）へ動かし、上部の導線と B4 の間（上から 25%。仮の値）に置く。
  // 粒が地図にあれば、一覧を閉じて B4 を開く（粒に輪が付く）。なければ（寿命が尽きた・読めていないなど）、動かして閉じるだけ。
  function viewOnMap(item: DropListItem) {
    const marker = markers?.find((m) => m.id === item.id) ?? null;
    if (map) {
      map.easeTo(
        viewOnMapCamera(
          marker ?? item.display_position,
          map.getZoom(),
          map.getContainer().clientHeight,
          VIEW_ON_MAP_MIN_ZOOM,
          VIEW_ON_MAP_TOP_RATIO,
        ),
      );
    }
    if (marker) onShowOnMap(item.id);
    else onClose();
  }

  return (
    <ListBody
      view={view}
      empty={
        <ListEmpty
          title="まだDropを拾っていません"
          action={
            <Button variant="secondary" onClick={onClose}>
              地図に戻る
            </Button>
          }
        >
          地図の光の粒に 25m
          まで近づいて、押してみてください。拾ったDropは、寿命が尽きるまでここで読めます
        </ListEmpty>
      }
      renderRow={(item) => (
        <PickedRow
          key={item.id}
          item={item}
          now={view.now}
          distance={rowDistanceLabel(item, position)}
          distanceFirst={view.sorting.sort === "near"}
          // オフラインのときは送れないので、O2 ボタンを出さない。
          showO2={online && item.in_range === true}
          o2={{
            position,
            block,
            onSent: (expiresAt) => drops.extend(item.id, expiresAt),
            onGone: () => drops.drop(item.id, getErrorMessage("not_found")),
            onLoginRequired,
            onOnboardingRequired,
          }}
          onOpen={() => onOpenDrop(item.id)}
          onViewOnMap={() => viewOnMap(item)}
        />
      )}
    />
  );
}
