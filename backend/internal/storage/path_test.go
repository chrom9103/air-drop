package storage

import (
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"
)

var pathPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\.webp$`)

func TestNewObjectPath(t *testing.T) {
	userID := uuid.New()
	p := NewObjectPath(userID, "webp")
	if !pathPattern.MatchString(p) {
		t.Errorf("NewObjectPath() = %q, want <user_id>/<uuid>.webp", p)
	}
	if !strings.HasPrefix(p, userID.String()+"/") {
		t.Errorf("NewObjectPath() の先頭のフォルダが利用者 ID ではありません: %q", p)
	}
	if !IsOwnedBy(p, userID) {
		t.Errorf("IsOwnedBy(NewObjectPath()) = false, want true")
	}
	if q := NewObjectPath(userID, "webp"); q == p {
		t.Error("NewObjectPath() が同じパスを2回返しました")
	}
}

func TestIsOwnedBy(t *testing.T) {
	owner := uuid.MustParse("6f1c2b3a-0000-4000-8000-000000000001")
	other := uuid.MustParse("6f1c2b3a-0000-4000-8000-000000000002")
	file := "a3b9c8d7-0000-4000-8000-0000000000ff"

	tests := []struct {
		name string
		path string
		want bool
	}{
		{"自分のフォルダ", owner.String() + "/" + file + ".webp", true},
		{"音声の拡張子", owner.String() + "/" + file + ".ogg", true},
		{"他人のフォルダ", other.String() + "/" + file + ".webp", false},
		{"空", "", false},
		{"フォルダだけ", owner.String() + "/", false},
		{"フォルダなし", file + ".webp", false},
		{"拡張子なし", owner.String() + "/" + file, false},
		{"空の拡張子", owner.String() + "/" + file + ".", false},
		{"拡張子が2つ", owner.String() + "/" + file + ".tar.gz", false},
		{"拡張子が大文字", owner.String() + "/" + file + ".WEBP", false},
		{"ファイル名が UUID でない", owner.String() + "/photo.webp", false},
		{"ファイル名の UUID が大文字", owner.String() + "/" + strings.ToUpper(file) + ".webp", false},
		{"フォルダの UUID が大文字", strings.ToUpper(owner.String()) + "/" + file + ".webp", false},
		{"ファイル名が波かっこの UUID", owner.String() + "/{" + file + "}.webp", false},
		{"余分な階層", owner.String() + "/x/" + file + ".webp", false},
		{"親へのパス", owner.String() + "/../" + other.String() + "/" + file + ".webp", false},
		{"先頭の /", "/" + owner.String() + "/" + file + ".webp", false},
		{"バケット名付き", Bucket + "/" + owner.String() + "/" + file + ".webp", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsOwnedBy(tt.path, owner); got != tt.want {
				t.Errorf("IsOwnedBy(%q) = %v, want %v", tt.path, got, tt.want)
			}
		})
	}
}
