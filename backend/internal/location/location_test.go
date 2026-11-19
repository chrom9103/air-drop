package location

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chrom9103/air-drop/backend/internal/problem"
)

func TestTooFast(t *testing.T) {
	const maxSpeed = 10.0 // m/s
	tests := []struct {
		name          string
		distanceM     float64
		prevAccuracyM float64
		accuracyM     float64
		elapsed       time.Duration
		want          bool
	}{
		{"止まっている（誤差の中のぶれ）", 40, 25, 20, time.Second, false},
		{"歩く速さ", 100, 5, 5, time.Minute, false},
		{"上限ちょうど", 110, 5, 5, 10 * time.Second, false},
		{"上限を少し超える", 111, 5, 5, 10 * time.Second, true},
		{"車の速さ", 500, 10, 10, 30 * time.Second, true},
		{"経過0秒で誤差を超えて動いた", 50, 10, 10, 0, true},
		{"経過時間がマイナスで誤差を超えて動いた", 50, 10, 10, -time.Second, true},
		{"経過0秒でも誤差の中なら通す", 15, 10, 10, 0, false},
		{"誤差が大きく差し引くと0以下", 80, 40, 45, time.Second, false},
		{"同じ場所", 0, 0, 0, time.Second, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tooFast(tt.distanceM, tt.prevAccuracyM, tt.accuracyM, tt.elapsed, maxSpeed)
			if got != tt.want {
				t.Errorf("tooFast(%v, %v, %v, %v) = %v, want %v",
					tt.distanceM, tt.prevAccuracyM, tt.accuracyM, tt.elapsed, got, tt.want)
			}
		})
	}
}

// 誤差が上限を超えたら、DB を使わずに断る（db に nil を渡しても動く）。
func TestVerify_LowAccuracyDoesNotUseDB(t *testing.T) {
	c := NewChecker(Config{MaxAccuracyM: 50, MaxSpeedMPS: 10})
	pos := Position{Lat: 35.5667, Lng: 139.4025, AccuracyM: 50.1}

	err := c.Verify(context.Background(), nil, pgtype.UUID{}, pos, time.Now())

	assertCode(t, err, problem.LowAccuracy)
}

// assertCode は、err が code の problem のエラーであることを確かめる。
func assertCode(t *testing.T, err error, code problem.Code) {
	t.Helper()
	var apiErr *problem.ApiError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error = %v (%T), want *problem.ApiError", err, err)
	}
	if apiErr.Code != code {
		t.Errorf("code = %q, want %q", apiErr.Code, code)
	}
	var statusErr huma.StatusError
	if errors.As(err, &statusErr) && statusErr.GetStatus() != code.Status() {
		t.Errorf("status = %d, want %d", statusErr.GetStatus(), code.Status())
	}
}
