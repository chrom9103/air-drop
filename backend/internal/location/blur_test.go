package location

import (
	"math"
	"math/rand/v2"
	"testing"
)

// テストの位置（相模原キャンパスのあたり）と、ぼかす幅。
const (
	testLat     = 35.567
	testLng     = 139.395
	testRadiusM = 5.0
)

// distanceM は、2点の距離（m）をハバーサインの式で求める。offset とは別の式で検算するために使う。
func distanceM(lat1, lng1, lat2, lng2 float64) float64 {
	const toRad = math.Pi / 180
	dLat := (lat2 - lat1) * toRad
	dLng := (lng2 - lng1) * toRad
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1*toRad)*math.Cos(lat2*toRad)*math.Sin(dLng/2)*math.Sin(dLng/2)
	return 2 * earthRadiusM * math.Asin(math.Sqrt(a))
}

// TestOffset_Direction は、u1 で方向、u2 で距離が決まることを、決まった値で確かめる。
func TestOffset_Direction(t *testing.T) {
	tests := []struct {
		name      string
		u1, u2    float64
		wantDistM float64
		wantNorth int // 北に動けば 1、南なら -1、動かなければ 0
		wantEast  int
	}{
		{"距離 0 なら動かない", 0.3, 0, 0, 0, 0},
		{"u1=0 は北", 0, 1, testRadiusM, 1, 0},
		{"u1=0.25 は東", 0.25, 1, testRadiusM, 0, 1},
		{"u1=0.5 は南", 0.5, 1, testRadiusM, -1, 0},
		{"u1=0.75 は西", 0.75, 1, testRadiusM, 0, -1},
		{"u2=0.25 なら半径の半分", 0, 0.25, testRadiusM / 2, 1, 0},
	}
	const tolM = 0.01 // 1cm
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			lat, lng := offset(testLat, testLng, testRadiusM, tt.u1, tt.u2)
			if d := distanceM(testLat, testLng, lat, lng); math.Abs(d-tt.wantDistM) > tolM {
				t.Errorf("distance = %.4fm, want %.4fm", d, tt.wantDistM)
			}
			// 南北・東西の動きを、それぞれ1cmより大きいかで判定する
			north := sign(distanceM(testLat, testLng, lat, testLng), lat-testLat, tolM)
			east := sign(distanceM(testLat, testLng, testLat, lng), lng-testLng, tolM)
			if north != tt.wantNorth || east != tt.wantEast {
				t.Errorf("direction = (north %d, east %d), want (north %d, east %d)", north, east, tt.wantNorth, tt.wantEast)
			}
		})
	}
}

// sign は、動いた距離が tolM 以下なら 0、それより大きければ diff の符号を返す。
func sign(movedM, diff, tolM float64) int {
	switch {
	case movedM <= tolM:
		return 0
	case diff > 0:
		return 1
	default:
		return -1
	}
}

// newTestBlurrer は、種を固定した乱数を使う Blurrer を返す（テストの結果を毎回同じにする）。
func newTestBlurrer() *Blurrer {
	r := rand.New(rand.NewPCG(1, 2))
	return &Blurrer{radiusM: testRadiusM, random: r.Float64}
}

// TestBlur_WithinRadius は、ぼかした位置が、必ず元の位置から半径以内にあることを確かめる。
func TestBlur_WithinRadius(t *testing.T) {
	b := newTestBlurrer()
	for i := range 10000 {
		lat, lng := b.Blur(testLat, testLng)
		if d := distanceM(testLat, testLng, lat, lng); d > testRadiusM+1e-6 {
			t.Fatalf("sample %d: distance = %.6fm, want <= %.1fm", i, d, testRadiusM)
		}
	}
}

// TestBlur_UniformInDisk は、ぼかした位置が、円の中に偏りなく散らばることを確かめる。
//   - 半径の半分より内側に入るのは、面積の比で 1/4（√ を取らないと 1/2 になり、中心に偏る）
//   - 北東・北西・南東・南西の4つの向きに、それぞれ 1/4 ずつ散らばる
func TestBlur_UniformInDisk(t *testing.T) {
	const n = 20000
	const tol = 0.02
	b := newTestBlurrer()
	var inner int
	var quadrant [4]int
	for range n {
		lat, lng := b.Blur(testLat, testLng)
		if distanceM(testLat, testLng, lat, lng) <= testRadiusM/2 {
			inner++
		}
		q := 0
		if lat < testLat {
			q += 2
		}
		if lng < testLng {
			q++
		}
		quadrant[q]++
	}
	if got := float64(inner) / n; math.Abs(got-0.25) > tol {
		t.Errorf("半径の半分より内側の割合 = %.3f, want 0.25±%.2f", got, tol)
	}
	for q, c := range quadrant {
		if got := float64(c) / n; math.Abs(got-0.25) > tol {
			t.Errorf("向き %d の割合 = %.3f, want 0.25±%.2f", q, got, tol)
		}
	}
}

// TestNewBlurrer は、本番の乱数でも半径以内に収まり、呼ぶたびに違う位置になることを確かめる。
func TestNewBlurrer(t *testing.T) {
	b, err := NewBlurrer(testRadiusM)
	if err != nil {
		t.Fatal(err)
	}
	lat1, lng1 := b.Blur(testLat, testLng)
	lat2, lng2 := b.Blur(testLat, testLng)
	for _, p := range [][2]float64{{lat1, lng1}, {lat2, lng2}} {
		if d := distanceM(testLat, testLng, p[0], p[1]); d > testRadiusM+1e-6 {
			t.Errorf("distance = %.6fm, want <= %.1fm", d, testRadiusM)
		}
	}
	if lat1 == lat2 && lng1 == lng2 {
		t.Error("2回呼んで同じ位置になりました（乱数が効いていない）")
	}
}

// TestNewBlurrer_Invalid は、正の数でない半径と、上限（MaxBlurRadiusM）を超える半径を断ることを確かめる。
func TestNewBlurrer_Invalid(t *testing.T) {
	for _, r := range []float64{0, -1, math.NaN(), math.Inf(1), math.Inf(-1), MaxBlurRadiusM + 0.0001, 5000, 1e9} {
		if _, err := NewBlurrer(r); err == nil {
			t.Errorf("NewBlurrer(%v) がエラーになりません", r)
		}
	}
}

// TestNewBlurrer_Max は、上限ちょうどの半径は受け付けることを確かめる。
func TestNewBlurrer_Max(t *testing.T) {
	if _, err := NewBlurrer(MaxBlurRadiusM); err != nil {
		t.Errorf("NewBlurrer(%v) error = %v, want nil", MaxBlurRadiusM, err)
	}
}

// TestBlur_ZeroValuePanics は、NewBlurrer を通さずに作った Blurrer が、正確な位置を返さずに止まることを確かめる。
func TestBlur_ZeroValuePanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("ゼロ値の Blurrer で panic しません")
		}
	}()
	var b Blurrer
	b.Blur(testLat, testLng)
}

// TestCryptoFloat64_Range は、cryptoFloat64 が 0 以上 1 未満を返すことを確かめる。
func TestCryptoFloat64_Range(t *testing.T) {
	for range 10000 {
		if f := cryptoFloat64(); f < 0 || f >= 1 {
			t.Fatalf("cryptoFloat64() = %v, want [0, 1)", f)
		}
	}
}
