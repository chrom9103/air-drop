package location

import (
	"math"
	"math/rand/v2"
)

// earthRadiusM は、地球の平均半径（m）。数 m の移動なら、地球を球とみなした近似で十分。
const earthRadiusM = 6_371_008.8

// Blurrer は、Drop の display_location（地図に出すぼかした位置）を計算する（BE-09、docs/db.md §4.6）。
type Blurrer struct {
	radiusM float64
	// random は [0, 1) の一様乱数を返す。テストでは、決まった値を返すものに差し替える。
	random func() float64
}

// NewBlurrer は、最大 radiusM（m）だけずらす Blurrer を返す。値は config（LOCATION_BLUR_RADIUS_M）から渡す。
// 乱数は math/rand/v2 の既定の生成器（起動ごとにランダムな種を使う）を使い、ぼかし方を推測されにくくする。
func NewBlurrer(radiusM float64) *Blurrer {
	return &Blurrer{radiusM: radiusM, random: rand.Float64}
}

// Blur は、lat・lng を、ランダムな方向に 0〜radiusM のランダムな距離だけずらした位置を返す。
// 呼ぶたびに選び直すので、投稿ごとに1回だけ呼び、結果を drops.display_location に保存する（投稿後に変えない）。
// 位置は個人情報なので、元の位置もぼかした位置もログに出さない。
func (b *Blurrer) Blur(lat, lng float64) (float64, float64) {
	return offset(lat, lng, b.radiusM, b.random(), b.random())
}

// offset は、方向を u1、距離を u2（どちらも [0, 1) の一様乱数）から決めて、lat・lng をずらす。
//
//   - 方向 θ = 2π × u1（0 が北、π/2 が東）
//   - 距離 d = radiusM × √u2。√ を取ると、半径 radiusM の円の中に、面積あたり均等に散らばる。
//     √ を取らないと中心の近くに偏り、たくさん集めると元の位置を推測しやすくなる。
//
// 数 m の移動なので、緯度・経度 1 度あたりの距離を、その場所で一定とみなして計算する。
func offset(lat, lng, radiusM, u1, u2 float64) (float64, float64) {
	theta := 2 * math.Pi * u1
	d := radiusM * math.Sqrt(u2)
	dLat := d * math.Cos(theta) / earthRadiusM                               // 北に動く距離（ラジアン）
	dLng := d * math.Sin(theta) / (earthRadiusM * math.Cos(lat*math.Pi/180)) // 東に動く距離（ラジアン）
	return lat + dLat*180/math.Pi, lng + dLng*180/math.Pi
}
