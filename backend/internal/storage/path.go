package storage

import (
	"regexp"
	"strings"

	"github.com/google/uuid"
)

// extPattern は、パスの拡張子に使える文字（英小文字と数字、1〜10字）。
// どの拡張子を許可するか（webp など）は DEC-08 で決まるため、ここでは形だけを確かめる。
var extPattern = regexp.MustCompile(`^[a-z0-9]{1,10}$`)

// NewObjectPath は、userID の利用者がアップロードするファイルの、新しいパスを作る。
// 形は `<user_id>/<uuid>.<拡張子>`（バケット名を含まない。docs/db.md の Storage）。
// ext は先頭の . を付けずに渡す（例：webp）。
func NewObjectPath(userID uuid.UUID, ext string) string {
	return userID.String() + "/" + uuid.NewString() + "." + ext
}

// IsOwnedBy は、path が `<user_id>/<uuid>.<拡張子>` の形で、先頭のフォルダが userID かを返す。
// Drop を置くときに、自分のフォルダのファイルかを確かめるのに使う。
// UUID は小文字のハイフン区切りの形だけを受け付け、余分な階層、`..`、拡張子のないものは false にする。
func IsOwnedBy(path string, userID uuid.UUID) bool {
	folder, file, ok := strings.Cut(path, "/")
	if !ok || folder != userID.String() {
		return false
	}
	name, ext, ok := strings.Cut(file, ".")
	if !ok || !extPattern.MatchString(ext) {
		return false
	}
	id, err := uuid.Parse(name)
	return err == nil && id.String() == name
}
