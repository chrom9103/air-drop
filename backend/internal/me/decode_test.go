package me

import "testing"

// TestDecodeNickname_Accepts は、キーが nickname だけで値が文字列のオブジェクトなら、
// 空白や改行の入れ方によらず、その値を取り出すことを確かめる（断る形は TestUpdateMe_InvalidBody）。
func TestDecodeNickname_Accepts(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{"そのまま", `{"nickname":"あおぞら"}`, "あおぞら"},
		{"空白と改行", "\n {\n  \"nickname\" : \"あおぞら\"\n }\n", "あおぞら"},
		{"エスケープ", `{"nickname":"あお"}`, "あお"},
		{"空文字（長さは normalizeNickname が確かめる）", `{"nickname":""}`, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := decodeNickname([]byte(tt.body))
			if !ok || got != tt.want {
				t.Errorf("decodeNickname = %q, %v; want %q, true", got, ok, tt.want)
			}
		})
	}
}
