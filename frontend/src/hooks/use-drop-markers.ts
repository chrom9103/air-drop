"use client";

import { useEffect, useMemo, useState } from "react";
import { MARKER_TICK_MS } from "@/lib/map/config";
import {
  createMarkerSync,
  EMPTY_MARKERS,
  type MarkerSet,
  toMarkerChange,
  type VisibleMarker,
  visibleMarkers,
} from "@/lib/map/markers";
import { fetchDropMarkers } from "@/lib/map/markers-api";
import { createClient } from "@/lib/supabase/client";

// 光の粒の一覧を読み、Realtime で最新に保つ（FE-07、docs/pages/map.md）。
// 1. 先に drop_markers の変更（追加・更新・削除）の購読を始める。
// 2. 購読がつながったら（SUBSCRIBED）全件を読む。読み終えるまでに届いた変更は、全件の上に順に当てる（lib/map/markers.ts）。
// 3. つなぎ直したとき（もう一度 SUBSCRIBED になる）と、画面が表に戻ったときは、全件を読み直す。
//    スマホで裏に回っている間や、切れている間に届かなかった変更を取りこぼさないため。
// 4. 30 秒ごと（MARKER_TICK_MS）と、画面が表に戻ったときに、段階を計算し直し、期限を過ぎた粒を消す。
//    時刻は端末の時計を使う（ずれていれば、先消しの時刻と段階の境目もずれる）。
// 読めないときや購読できないときは、粒を出さない（理由の表示は FE-18）。
// loaded は、最初の全件の読み込みが終わったか（読めなかったときも true）。B2〜B4 で、一覧にない粒かを判断するのに使う。
export function useDropMarkers(): {
  markers: VisibleMarker[];
  loaded: boolean;
} {
  const [markers, setMarkers] = useState<MarkerSet>(EMPTY_MARKERS);
  const [loaded, setLoaded] = useState(false);
  const [now, setNow] = useState(() => Date.now());

  useEffect(() => {
    const supabase = createClient();
    const sync = createMarkerSync(setMarkers);
    let controller: AbortController | null = null;

    function reload() {
      controller?.abort();
      const current = new AbortController();
      controller = current;
      const token = sync.begin();
      void fetchDropMarkers(current.signal).then((list) => {
        if (current.signal.aborted) return;
        sync.finish(token, list);
        setLoaded(true);
      });
    }

    // wait: サーバー側で変更の購読が確立してから SUBSCRIBED を返す。
    // 確立する前に全件を読むと、そのすき間の変更を取りこぼすため。
    const channel = supabase
      .channel("drop-markers", {
        config: { postgres_changes_options: { wait: true } },
      })
      .on(
        "postgres_changes",
        { event: "*", schema: "public", table: "drop_markers" },
        (payload) => {
          const change = toMarkerChange(payload);
          if (change) sync.change(change);
        },
      )
      .subscribe((status) => {
        if (status === "SUBSCRIBED") reload();
      });

    const tick = window.setInterval(() => setNow(Date.now()), MARKER_TICK_MS);

    function onVisibilityChange() {
      if (document.visibilityState !== "visible") return;
      setNow(Date.now());
      reload();
    }
    document.addEventListener("visibilitychange", onVisibilityChange);

    return () => {
      document.removeEventListener("visibilitychange", onVisibilityChange);
      window.clearInterval(tick);
      controller?.abort();
      void supabase.removeChannel(channel);
    };
  }, []);

  const visible = useMemo(() => visibleMarkers(markers, now), [markers, now]);
  return { markers: visible, loaded };
}
