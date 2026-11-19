package me

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/chrom9103/air-drop/backend/internal/profile"
)

// TestState_Tank は、O2 のタンクの状態を、最後に O2 を送った時刻から 1 時間で満タンになるとして計算することを確かめる。
func TestState_Tank(t *testing.T) {
	now := time.Date(2026, 10, 27, 3, 0, 0, 0, time.UTC)
	ago := func(d time.Duration) *time.Time { v := now.Add(-d); return &v }

	tests := []struct {
		name        string
		lastUsed    *time.Time
		wantReady   bool
		wantReadyAt *time.Time
	}{
		{"送ったことがない（作成直後）", nil, true, nil},
		{"送った直後", ago(0), false, ptr(now.Add(time.Hour))},
		{"20分前に送った", ago(20 * time.Minute), false, ptr(now.Add(40 * time.Minute))},
		{"ちょうど1時間前に送った", ago(time.Hour), true, nil},
		{"2時間前に送った", ago(2 * time.Hour), true, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := state(profile.Profile{ID: uuid.New(), Role: profile.RoleUser, O2LastUsedAt: tt.lastUsed}, now)
			if got.O2.Ready != tt.wantReady {
				t.Errorf("ready = %v, want %v", got.O2.Ready, tt.wantReady)
			}
			switch {
			case tt.wantReadyAt == nil && got.O2.ReadyAt != nil:
				t.Errorf("ready_at = %v, want nil", *got.O2.ReadyAt)
			case tt.wantReadyAt != nil && (got.O2.ReadyAt == nil || !got.O2.ReadyAt.Equal(*tt.wantReadyAt)):
				t.Errorf("ready_at = %v, want %v", got.O2.ReadyAt, *tt.wantReadyAt)
			}
		})
	}
}

// TestState_Profile は、権限・ニックネーム・同意・投稿停止を profiles の行から写すことを確かめる。
func TestState_Profile(t *testing.T) {
	now := time.Now()
	nickname := "あおぞら"

	got := state(profile.Profile{
		ID:                 uuid.New(),
		Role:               profile.RoleAdmin,
		Nickname:           &nickname,
		GuidelinesAgreedAt: &now,
		SuspendedAt:        &now,
	}, now)
	if got.Role != "admin" || got.Nickname == nil || *got.Nickname != nickname || !got.GuidelinesAgreed || !got.Suspended {
		t.Errorf("state = role %q, nickname set %v, agreed %v, suspended %v; want admin, set, true, true",
			got.Role, got.Nickname != nil, got.GuidelinesAgreed, got.Suspended)
	}

	got = state(profile.Profile{ID: uuid.New(), Role: profile.RoleUser}, now)
	if got.Role != "user" || got.Nickname != nil || got.GuidelinesAgreed || got.Suspended {
		t.Errorf("state = role %q, nickname set %v, agreed %v, suspended %v; want user, nil, false, false",
			got.Role, got.Nickname != nil, got.GuidelinesAgreed, got.Suspended)
	}
}

// TestNormalizeNickname は、前後の空白を除いて 1〜NicknameMaxRunes 字（コードポイント）だけを受け付けることを確かめる。
func TestNormalizeNickname(t *testing.T) {
	tests := []struct {
		name   string
		raw    string
		want   string
		wantOK bool
	}{
		{"そのまま", "あおぞら", "あおぞら", true},
		{"前後の空白を除く", "  あおぞら\t", "あおぞら", true},
		{"全角の空白も除く", "　あおぞら　", "あおぞら", true},
		{"間の空白は残す", "あお ぞら", "あお ぞら", true},
		{"1字", "あ", "あ", true},
		{"上限ちょうど", strings.Repeat("あ", NicknameMaxRunes), strings.Repeat("あ", NicknameMaxRunes), true},
		{"絵文字は1字", strings.Repeat("😀", NicknameMaxRunes), strings.Repeat("😀", NicknameMaxRunes), true},
		{"空", "", "", false},
		{"空白だけ", " 　 ", "", false},
		{"上限を超える", strings.Repeat("あ", NicknameMaxRunes+1), "", false},
		{"UTF-8 として壊れている", "\xff\xfe", "", false},
		// 除く空白は、フロント（JavaScript の trim）と揃える
		{"改行・タブも除く", "\n\tあおぞら\r\n", "あおぞら", true},
		{"U+FEFF（BOM）は除く", "\uFEFFあおぞら\uFEFF", "あおぞら", true},
		{"U+FEFF を除けば上限ちょうど", strings.Repeat("あ", NicknameMaxRunes) + "\uFEFF", strings.Repeat("あ", NicknameMaxRunes), true},
		{"U+0085（NEL）は除かない", "\u0085あおぞら", "\u0085あおぞら", true},
		{"U+0085 だけでも1字", "\u0085", "\u0085", true},
		{"U+2028・U+3000 は除く", "\u2028\u3000あおぞら", "あおぞら", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := normalizeNickname(tt.raw)
			if ok != tt.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tt.wantOK)
			}
			if ok && got != tt.want {
				t.Errorf("nickname = %q, want %q", got, tt.want)
			}
		})
	}
}

func ptr[T any](v T) *T { return &v }
