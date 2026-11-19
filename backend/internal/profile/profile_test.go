package profile

import (
	"testing"
	"time"
)

// TestProfile_TankFullAt は、最後に O2 を送った時刻から TankRefill で満タンになるとして、
// 満タンでなければ満タンになる時刻を返すことを確かめる。
func TestProfile_TankFullAt(t *testing.T) {
	now := time.Date(2026, 10, 27, 3, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) *time.Time { v := now.Add(-d); return &v }

	tests := []struct {
		name        string
		lastUsed    *time.Time
		wantFilling bool
		wantFullAt  time.Time
	}{
		{"送ったことがない（作成直後）", nil, false, time.Time{}},
		{"送った直後", ago(0), true, now.Add(TankRefill)},
		{"20分前に送った", ago(20 * time.Minute), true, now.Add(40 * time.Minute)},
		{"ちょうど TankRefill 前に送った", ago(TankRefill), false, time.Time{}},
		{"2時間前に送った", ago(2 * time.Hour), false, time.Time{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fullAt, filling := Profile{O2LastUsedAt: tt.lastUsed}.TankFullAt(now)
			if filling != tt.wantFilling {
				t.Fatalf("filling = %v, want %v", filling, tt.wantFilling)
			}
			if filling && !fullAt.Equal(tt.wantFullAt) {
				t.Errorf("fullAt = %v, want %v", fullAt, tt.wantFullAt)
			}
		})
	}
}

// TestTankRefill は、タンクが満タンになるまでの時間が docs/db.md の値（1時間）であることを確かめる。
func TestTankRefill(t *testing.T) {
	if TankRefill != time.Hour {
		t.Errorf("TankRefill = %v, want 1h", TankRefill)
	}
}
