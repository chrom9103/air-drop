//go:build acceptance

package acceptance

// API-02: アップロード用の署名付き URL の発行（docs/api/v1/uploads.md）
//   POST /v1/uploads
//
// 形式とサイズの上限は未決（DEC-08）。provisional_test.go の仮の値で確かめる。
// 音声の形式は案（Opus）の入れ物が決まっていない（FE-13 で iOS Safari を確かめる）ので、音声の成功は確かめない。

import (
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/chrom9103/air-drop/backend/internal/problem"
)

var api02Upload = endpoint{
	Method: http.MethodPost,
	Path:   "/v1/uploads",
	Body:   map[string]any{"kind": "image", "content_type": provisionalImageContentType, "size_bytes": 148000},
}

func TestAPI02_OpenAPI(t *testing.T) {
	checkInOpenAPI(t, api02Upload)
}

func TestAPI02_Auth(t *testing.T) {
	h := newHarness(t)
	checkAuthRequired(t, h, api02Upload)
	checkGuidelinesRequired(t, h, api02Upload)
}

func TestAPI02_IssueImageUploadURL(t *testing.T) {
	h := newHarness(t)
	u := h.newUser(agreed())
	now := h.dbNow()

	r := h.as(u, api02Upload.Method, api02Upload.Path, api02Upload.Body)
	expectStatus(t, r, http.StatusOK)
	body := r.object(t)
	assertKeysPresent(t, body, "path", "upload_url", "expires_at")

	// path は <user_id>/<uuid>.<拡張子>（docs/db.md の Storage）。バケット名は含めない。
	path, _ := body["path"].(string)
	want := regexp.MustCompile(`^` + regexp.QuoteMeta(u.ID) + `/[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}\.webp$`)
	if !want.MatchString(path) {
		t.Errorf("path = %q, want <自分の ID>/<uuid>.webp", path)
	}

	// 署名付き URL は Supabase の Storage のもので、Go を経由しない（docs/api/README.md §3.4）。
	uploadURL, _ := body["upload_url"].(string)
	if !strings.HasPrefix(uploadURL, h.fake.StorageURL()) {
		t.Error("upload_url が Supabase の Storage の URL ではありません")
	}
	if !slices.Contains(h.fake.UploadSigned(), path) {
		t.Error("Storage に、返した path のアップロード用の署名付き URL を頼んでいません")
	}
	assertNear(t, "expires_at", parseTime(t, body["expires_at"]), now.Add(provisionalSignedURLTTL), 2*time.Minute)
}

func TestAPI02_Rejects(t *testing.T) {
	h := newHarness(t)
	u := h.newUser(agreed())

	cases := []struct {
		name string
		body map[string]any
	}{
		{"kind が不正", map[string]any{"kind": "video", "content_type": provisionalImageContentType, "size_bytes": 1000}},
		{"kind がない", map[string]any{"content_type": provisionalImageContentType, "size_bytes": 1000}},
		{"許可しない形式", map[string]any{"kind": "image", "content_type": provisionalDisallowedContentType, "size_bytes": 1000}},
		{"音声なのに画像の形式", map[string]any{"kind": "audio", "content_type": provisionalImageContentType, "size_bytes": 1000}},
		{"上限を超えるサイズ", map[string]any{"kind": "image", "content_type": provisionalImageContentType, "size_bytes": provisionalImageMaxBytes * 5}},
		{"サイズが 0", map[string]any{"kind": "image", "content_type": provisionalImageContentType, "size_bytes": 0}},
		{"サイズが負", map[string]any{"kind": "image", "content_type": provisionalImageContentType, "size_bytes": -1}},
		{"サイズがない", map[string]any{"kind": "image", "content_type": provisionalImageContentType}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			expectProblem(t, h.as(u, http.MethodPost, "/v1/uploads", c.body), problem.InvalidRequest)
		})
	}
	if n := len(h.fake.UploadSigned()); n != 0 {
		t.Errorf("断ったリクエストで、署名付き URL を %d 回頼んでいます", n)
	}
}
