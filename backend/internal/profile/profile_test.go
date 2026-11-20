package profile

import (
	"testing"
	"time"
)

// TestTankFullAt は、最後に O2 を送ってから TankRefill で満タンになるとして、満タンになる時刻を返すことを確かめる。
func TestTankFullAt(t *testing.T) {
	now := time.Date(2026, 10, 27, 3, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) *time.Time { v := now.Add(-d); return &v }
	tests := []struct {
		name        string
		lastUsed    *time.Time
		wantFilling bool
		wantFullAt  time.Time
	}{
		{"送ったことがない", nil, false, time.Time{}},
		{"送った直後", ago(0), true, now.Add(TankRefill)},
		{"満タンの直前", ago(TankRefill - time.Second), true, now.Add(time.Second)},
		{"ちょうど満タン", ago(TankRefill), false, time.Time{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fullAt, filling := Profile{O2LastUsedAt: tt.lastUsed}.TankFullAt(now)
			if filling != tt.wantFilling || !fullAt.Equal(tt.wantFullAt) {
				t.Errorf("TankFullAt = (%v, %v), want (%v, %v)", fullAt, filling, tt.wantFullAt, tt.wantFilling)
			}
		})
	}
}

// TestIsAdmin は、Role が admin のときだけ管理者とすることを確かめる。
func TestIsAdmin(t *testing.T) {
	tests := []struct {
		role string
		want bool
	}{
		{RoleAdmin, true},
		{"user", false},
		{"", false},
		{"Admin", false},
	}
	for _, tt := range tests {
		t.Run(tt.role, func(t *testing.T) {
			if got := (Profile{Role: tt.role}).IsAdmin(); got != tt.want {
				t.Errorf("IsAdmin() = %v, want %v", got, tt.want)
			}
		})
	}
}
