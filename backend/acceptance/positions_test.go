//go:build acceptance

package acceptance

import (
	"fmt"
	"net/url"
)

// latLng は、緯度と経度。
type latLng struct {
	Lat float64
	Lng float64
}

// metersPerDegreeLat は、緯度 1 度あたりのおおよその距離（m）。
// 判定の境界から十分離れた距離だけを使うので、この近似で足りる。
const metersPerDegreeLat = 111_000.0

// campusCenter は、相模原キャンパスの中の点（supabase/data/campus-boundary.geojson の外接矩形の中心）。
// 境界から 190m 以上離れているので、ここから北へ 100m 以内の点もキャンパスの中にある。
var campusCenter = latLng{Lat: 35.5666705, Lng: 139.4024722}

// outsideCampus は、キャンパスの外の点（campusCenter から北へ約 1.5km）。
var outsideCampus = latLng{Lat: 35.5800000, Lng: 139.4024722}

// north は、p から北へ meters だけ動かした点を返す。
func (p latLng) north(meters float64) latLng {
	return latLng{Lat: p.Lat + meters/metersPerDegreeLat, Lng: p.Lng}
}

// position は、リクエストの本文に入れる現在地（docs/api/README.md §3.1）。
type position struct {
	Lat       float64 `json:"lat"`
	Lng       float64 `json:"lng"`
	AccuracyM float64 `json:"accuracy_m"`
}

// at は、p に誤差 accuracyM を付けた現在地を返す。
func (p latLng) at(accuracyM float64) position {
	return position{Lat: p.Lat, Lng: p.Lng, AccuracyM: accuracyM}
}

// query は、一覧の in_range を判定するためのクエリ（lat、lng、accuracy_m）を返す。
func (p position) query() string {
	v := url.Values{}
	v.Set("lat", fmt.Sprint(p.Lat))
	v.Set("lng", fmt.Sprint(p.Lng))
	v.Set("accuracy_m", fmt.Sprint(p.AccuracyM))
	return v.Encode()
}

// positionBody は、位置だけを送るリクエストの本文（拾う、O2 を送る）。
func positionBody(p position) map[string]any {
	return map[string]any{"position": p}
}
