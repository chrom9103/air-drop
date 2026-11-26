"use client";

import { type Map as MapLibreMap, Marker } from "maplibre-gl";
import { useEffect, useRef } from "react";
import { LocateIcon } from "@/components/ui/icons";
import { useGeolocation } from "@/hooks/use-geolocation";
import type { CampusBoundary } from "@/lib/map/campus";
import { LOCATE_ZOOM } from "@/lib/map/config";
import { staleSince } from "@/lib/location/map-status";
import {
  displayedPosition,
  isInsideCampus,
  nextHeading,
} from "@/lib/map/location";
import { setLocationCircles } from "./location-layer";
import {
  createLocationMarkerElement,
  type LocationMarkerElement,
} from "./location-marker";

type Props = {
  // スタイルを読み終えて、現在地の円のレイヤーを足した地図。それまでは null。
  map: MapLibreMap | null;
  // キャンパスの境界。読めていなければ null。
  boundary: CampusBoundary | null;
  // 「現在地へ」ボタンを出すか。C1 のプレビュー（P2）の間は隠す（地図を動かせないようにしているため）。
  showButton: boolean;
};

// 地図の上の現在地（FE-06）：印（矢印か円）、誤差の円、25m の円、「現在地へ」ボタン。
// 位置情報の許可は A3 で取ってあるので、地図を開いたら監視を始める。
// 現在地を更新できず直前の位置を出しているときは、印と円を灰色にする（FE-18。知らせる札は map-status-view.tsx）。
// 位置は個人情報なので、console や localStorage に出さない。最後の向きも、この画面を開いている間だけ覚える。
export function CurrentLocation({ map, boundary, showButton }: Props) {
  const geo = useGeolocation(true);
  const position = displayedPosition(geo);
  const stale = staleSince(geo) !== null;
  const markerRef = useRef<{
    marker: Marker;
    view: LocationMarkerElement;
  } | null>(null);
  const headingRef = useRef<number | null>(null);
  const flownRef = useRef(false);

  // 印を作る。地図が変わったら作り直す。
  useEffect(() => {
    if (!map) return;
    const view = createLocationMarkerElement();
    const marker = new Marker({
      element: view.element,
      rotationAlignment: "map",
    });
    markerRef.current = { marker, view };
    return () => {
      marker.remove();
      markerRef.current = null;
    };
  }, [map]);

  // 印と 2 つの円を、現在地に合わせる。出さないときは消す。
  useEffect(() => {
    const current = markerRef.current;
    if (!map || !current) return;
    setLocationCircles(map, position, stale);
    if (!position) {
      current.marker.remove();
      return;
    }
    const heading = nextHeading(headingRef.current, position.heading);
    headingRef.current = heading;
    current.view.show(heading !== null, stale);
    current.marker
      .setLngLat([position.lng, position.lat])
      .setRotation(heading ?? 0)
      .addTo(map);
  }, [map, position, stale]);

  // 最初に現在地と境界の両方が分かったときに一度だけ、キャンパスの中にいれば現在地に移る。
  // 外にいれば、キャンパス全体を見せたままにする。
  useEffect(() => {
    if (flownRef.current || !map || !position || !boundary) return;
    // 判定は一度だけなので、外にいたときも済んだことにする。
    flownRef.current = true;
    const center: [number, number] = [position.lng, position.lat];
    if (isInsideCampus(center, boundary)) {
      map.easeTo({ center, zoom: LOCATE_ZOOM });
    }
  }, [map, position, boundary]);

  if (!map || !position || !showButton) return null;

  // 押すと現在地に移る。動かせる範囲（maxBounds）の外へは移れない。
  // 位置が出ていないときはボタンを出さない（理由は地図の帯・札で出す。map-status-view.tsx）。
  return (
    <button
      type="button"
      aria-label="現在地へ移る"
      onClick={() =>
        map.easeTo({ center: [position.lng, position.lat], zoom: LOCATE_ZOOM })
      }
      className="absolute right-[26px] bottom-[92px] inline-flex size-11 cursor-pointer items-center justify-center rounded-full border border-line bg-white text-primary shadow-float focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
    >
      <LocateIcon />
    </button>
  );
}
