package location

import (
	cryptorand "crypto/rand"
	"encoding/binary"
	"fmt"
	"math"
)

// earthRadiusM は、地球の平均半径（m）。
const earthRadiusM = 6_371_008.8

// MaxBlurRadiusM は、ぼかす幅（LOCATION_BLUR_RADIUS_M）の上限（m）。
// 25m の円の中に見える光の粒は、正確な位置からは最大 25m ＋ 幅 だけ離れる。拾えるのは 25m ＋ 誤差 以内なので、
// 幅が誤差以下なら必ず拾える。requirements.md §6.1 の試算と同じ誤差 10m で成り立つよう、上限を 10m にする
// （仮の値 5m の2倍で、QA-01 の実測で広げる余地も残す。docs/db.md §4.6）。
// 単位の間違い（5000 など）で、表示位置がキャンパスの外に出たり、緯度が ±90 を超えたりしないよう、起動時に断る。
// 設定値にはしない（ぼかす幅そのものは設定値で、ここはその安全のための上限）。
const MaxBlurRadiusM = 10

// Blurrer は、Drop の display_location（地図に出すぼかした位置）を計算する（BE-09、docs/db.md §4.6）。
// 必ず NewBlurrer で作る。
type Blurrer struct {
	radiusM float64
	random  func() float64 // [0, 1) の乱数を返す
}

// NewBlurrer は、最大 radiusM（m）だけずらす Blurrer を返す。値は config（LOCATION_BLUR_RADIUS_M）から渡す。
// radiusM が正の数でなければエラーを返す（0 を許すと、正確な位置がそのまま地図に出てしまう）。
// MaxBlurRadiusM を超えてもエラーを返す（NaN・+Inf もここで断る）。
func NewBlurrer(radiusM float64) (*Blurrer, error) {
	if !(radiusM > 0) {
		return nil, fmt.Errorf("location: ぼかす半径は正の数にしてください（%v）", radiusM)
	}
	if radiusM > MaxBlurRadiusM {
		return nil, fmt.Errorf("location: ぼかす半径は %vm 以下にしてください（%v）", MaxBlurRadiusM, radiusM)
	}
	return &Blurrer{radiusM: radiusM, random: cryptoFloat64}, nil
}

// Blur は、lat・lng を、ランダムな方向に 0〜radiusM のランダムな距離だけずらした位置を返す。
// 呼ぶたびに選び直すので、投稿ごとに1回だけ呼び、結果を drops.display_location に保存する（投稿後に変えない）。
// 位置の確認（キャンパスの範囲内か）を通った位置だけを渡す前提で、極（緯度 ±90）や経度 ±180 の近くは考えない。
func (b *Blurrer) Blur(lat, lng float64) (float64, float64) {
	if !(b.radiusM > 0) {
		// &Blurrer{} のように NewBlurrer を通さずに作ると、半径が 0 で正確な位置がそのまま出てしまう。
		// 黙って返さず、プログラムの誤りとして止める。
		panic("location: Blurrer は NewBlurrer で作ってください")
	}
	return offset(lat, lng, b.radiusM, b.random(), b.random())
}

// offset は、u1 で方向、u2 で距離を決めて、lat・lng をずらす（u1・u2 は [0, 1) の数）。
// 距離に sqrt をかけるのは、円の中に偏りなく散らばらせるため（そのままだと中心に集まる）。
// 経度の1度の長さは緯度によって変わるので、cos(lat) で割る。cos(lat) が 0 に近い極の付近では使えない。
func offset(lat, lng, radiusM, u1, u2 float64) (float64, float64) {
	theta := 2 * math.Pi * u1
	d := radiusM * math.Sqrt(u2)
	dLat := d * math.Cos(theta) / earthRadiusM                               // 北に動く距離（ラジアン）
	dLng := d * math.Sin(theta) / (earthRadiusM * math.Cos(lat*math.Pi/180)) // 東に動く距離（ラジアン）
	return lat + dLat*180/math.Pi, lng + dLng*180/math.Pi
}

// cryptoFloat64 は、crypto/rand を使って [0, 1) の乱数を返す。
// ぼかし方を推測されないように、暗号に使える乱数にする。
func cryptoFloat64() float64 {
	var b [8]byte
	_, _ = cryptorand.Read(b[:]) // Go 1.24 以降の crypto/rand.Read は、エラーを返さない
	// 上位 53 ビットを使う（float64 が正確に表せるのは 53 ビットまで）。
	return float64(binary.BigEndian.Uint64(b[:])>>11) / (1 << 53)
}
