package upload

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"
	"github.com/google/uuid"

	"github.com/chrom9103/air-drop/backend/internal/auth"
	"github.com/chrom9103/air-drop/backend/internal/problem"
	"github.com/chrom9103/air-drop/backend/internal/profile"
	"github.com/chrom9103/air-drop/backend/internal/storage"
)

// secretURL は、偽の Signer が返す署名付き URL。エラーのときにレスポンスやログに出ていないかも確かめる。
const secretURL = "https://example.supabase.co/storage/v1/object/upload/sign/drops/x?token=secret-upload-token"

// fakeSigner は、Signer の偽物。頼まれたパスを記録する。
type fakeSigner struct {
	expiresAt time.Time
	err       error
	// onSign は、SignUpload の中で呼ぶ（発行の途中でクライアントが切断した、などを作る）
	onSign func()
	paths  []string
}

func (f *fakeSigner) SignUpload(_ context.Context, path string) (storage.SignedURL, error) {
	f.paths = append(f.paths, path)
	if f.onSign != nil {
		f.onSign()
	}
	if f.err != nil {
		return storage.SignedURL{}, f.err
	}
	return storage.SignedURL{URL: secretURL, ExpiresAt: f.expiresAt}, nil
}

// newTestAPI は、本番（server.New）と同じ順で認証・認可のミドルウェアを付け、/v1/uploads を登録した API を作る。
// トークンの値をそのまま利用者 ID として扱う。agreed が false なら、ガイドラインに未同意の利用者にする。
func newTestAPI(t *testing.T, s Signer, agreed bool) humatest.TestAPI {
	t.Helper()
	config := huma.DefaultConfig("test", "1.0.0")
	config.OpenAPI.OnAddOperation = append(config.OpenAPI.OnAddOperation, problem.DocumentRequestErrors)
	_, api := humatest.New(t, config)
	verifier := auth.VerifierFunc(func(_ context.Context, token string) (uuid.UUID, error) {
		return uuid.Parse(token)
	})
	ensure := auth.ProfileEnsurerFunc(func(_ context.Context, id uuid.UUID) (profile.Profile, error) {
		p := profile.Profile{ID: id, Role: "user"}
		if agreed {
			at := time.Now()
			p.GuidelinesAgreedAt = &at
		}
		return p, nil
	})
	api.UseMiddleware(auth.Authenticate(api, verifier))
	api.UseMiddleware(auth.Authorize(api, ensure))
	New(s).Register(api)
	return api
}

// post は、利用者 userID として body（JSON の文字列）を ctx で送る。
func post(ctx context.Context, api humatest.TestAPI, userID uuid.UUID, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(ctx, http.MethodPost, "/v1/uploads", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+userID.String())
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	api.Adapter().ServeHTTP(rec, req)
	return rec
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not JSON: %q", rec.Body.String())
	}
	return body
}

func requestBody(kind, contentType string, size int64) string {
	b, _ := json.Marshal(map[string]any{"kind": kind, "content_type": contentType, "size_bytes": size})
	return string(b)
}

// captureProblemLogs は、problem のロガーの出力を、テストの間だけ取り出す。
func captureProblemLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	problem.SetLogger(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { problem.SetLogger(slog.New(slog.DiscardHandler)) })
	return &buf
}

// TestCreateUpload は、許可する形式で、自分のフォルダのパスと、Storage が発行した署名付き URL を返すことを確かめる。
func TestCreateUpload(t *testing.T) {
	tests := []struct {
		name        string
		kind        string
		contentType string
		size        int64
		wantExt     string
	}{
		{"WebP", "image", "image/webp", 148000, ".webp"},
		{"JPEG", "image", "image/jpeg", 148000, ".jpg"},
		{"WebM", "audio", "audio/webm", 60000, ".webm"},
		{"MP4", "audio", "audio/mp4", 60000, ".m4a"},
		{"パラメーター付き", "audio", "audio/webm;codecs=opus", 60000, ".webm"},
		{"パラメーターの前後に空白", "audio", "audio/mp4; codecs=mp4a.40.2", 60000, ".m4a"},
		{"大文字", "image", "Image/WebP", 148000, ".webp"},
		{"画像の上限ちょうど", "image", "image/webp", ImageMaxBytes, ".webp"},
		{"音声の上限ちょうど", "audio", "audio/webm", AudioMaxBytes, ".webm"},
		{"1バイト", "image", "image/jpeg", 1, ".jpg"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expiresAt := time.Date(2026, 10, 27, 12, 10, 0, 0, time.FixedZone("JST", 9*60*60))
			s := &fakeSigner{expiresAt: expiresAt}
			userID := uuid.New()

			rec := post(context.Background(), newTestAPI(t, s, true), userID, requestBody(tt.kind, tt.contentType, tt.size))

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want %d: %s", rec.Code, http.StatusOK, rec.Body.String())
			}
			body := decode(t, rec)
			path, _ := body["path"].(string)
			if !storage.IsOwnedBy(path, userID) || !strings.HasSuffix(path, tt.wantExt) {
				t.Errorf("path = %q, want <user_id>/<uuid>%s", path, tt.wantExt)
			}
			if len(s.paths) != 1 || s.paths[0] != path {
				t.Errorf("SignUpload paths = %q, want [%q]", s.paths, path)
			}
			if body["upload_url"] != secretURL {
				t.Errorf("upload_url = %v, want the signed URL", body["upload_url"])
			}
			if body["expires_at"] != "2026-10-27T03:10:00Z" {
				t.Errorf("expires_at = %v, want 2026-10-27T03:10:00Z (UTC)", body["expires_at"])
			}
		})
	}
}

// TestCreateUpload_Rejects は、許可しない種類・形式・サイズや、形の誤ったボディを 400 invalid_request にし、
// 署名付き URL を頼まないことを確かめる。
func TestCreateUpload_Rejects(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{"画像の上限を超える", requestBody("image", "image/webp", ImageMaxBytes+1)},
		{"音声の上限を超える", requestBody("audio", "audio/webm", AudioMaxBytes+1)},
		{"音声に画像の上限", requestBody("audio", "audio/mp4", ImageMaxBytes)},
		{"音声なのに画像の形式", requestBody("audio", "image/webp", 1000)},
		{"画像なのに音声の形式", requestBody("image", "audio/webm", 1000)},
		{"許可しない画像の形式", requestBody("image", "image/png", 1000)},
		{"許可しない形式", requestBody("image", "application/pdf", 1000)},
		{"形式が空", requestBody("image", "", 1000)},
		{"読めない形式", requestBody("image", "image/", 1000)},
		{"形式だけで種類がない", requestBody("image", "webp", 1000)},
		{"kind が不正", requestBody("video", "image/webp", 1000)},
		{"サイズが 0", requestBody("image", "image/webp", 0)},
		{"サイズが負", requestBody("image", "image/webp", -1)},
		{"kind がない", `{"content_type":"image/webp","size_bytes":1000}`},
		{"content_type がない", `{"kind":"image","size_bytes":1000}`},
		{"size_bytes がない", `{"kind":"image","content_type":"image/webp"}`},
		{"サイズが小数", `{"kind":"image","content_type":"image/webp","size_bytes":1.5}`},
		{"サイズが文字列", `{"kind":"image","content_type":"image/webp","size_bytes":"1000"}`},
		{"知らないキーがある", `{"kind":"image","content_type":"image/webp","size_bytes":1000,"path":"x/y.webp"}`},
		{"壊れた JSON", `{"kind":"image"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &fakeSigner{}
			rec := post(context.Background(), newTestAPI(t, s, true), uuid.New(), tt.body)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d: %s", rec.Code, http.StatusBadRequest, rec.Body.String())
			}
			if body := decode(t, rec); body["code"] != string(problem.InvalidRequest) {
				t.Errorf("code = %v, want %q", body["code"], problem.InvalidRequest)
			}
			if len(s.paths) != 0 {
				t.Errorf("SignUpload was called %d times for an invalid body", len(s.paths))
			}
		})
	}
}

// TestCreateUpload_RequiresAgreement は、未同意なら 403 guidelines_required で断り、署名付き URL を頼まないことを確かめる。
func TestCreateUpload_RequiresAgreement(t *testing.T) {
	s := &fakeSigner{}
	rec := post(context.Background(), newTestAPI(t, s, false), uuid.New(), requestBody("image", "image/webp", 1000))

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusForbidden)
	}
	if body := decode(t, rec); body["code"] != string(problem.GuidelinesRequired) {
		t.Errorf("code = %v, want %q", body["code"], problem.GuidelinesRequired)
	}
	if len(s.paths) != 0 {
		t.Error("SignUpload was called without agreement")
	}
}

// TestCreateUpload_StorageError は、Storage の失敗を 500 internal_error にし、
// レスポンスとログに、パスやエラーの文言を出さないことを確かめる。
func TestCreateUpload_StorageError(t *testing.T) {
	logs := captureProblemLogs(t)
	userID := uuid.New()
	s := &fakeSigner{err: errors.New("storage: sign upload failed: status 503")}

	rec := post(context.Background(), newTestAPI(t, s, true), userID, requestBody("image", "image/webp", 1000))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	if body := decode(t, rec); body["code"] != string(problem.InternalError) {
		t.Errorf("code = %v, want %q", body["code"], problem.InternalError)
	}
	for name, out := range map[string]string{"body": rec.Body.String(), "logs": logs.String()} {
		for _, secret := range []string{userID.String(), "sign upload failed", secretURL} {
			if strings.Contains(out, secret) {
				t.Errorf("%s leaks %q: %s", name, secret, out)
			}
		}
	}
	if !strings.Contains(logs.String(), `"msg":"error response"`) {
		t.Errorf("storage error is not logged: %s", logs.String())
	}
}

// TestCreateUpload_ClientCanceled は、発行の途中でクライアントが切断したら、
// 500 にせず（5xx として記録せず）、499 で終えることを確かめる。
func TestCreateUpload_ClientCanceled(t *testing.T) {
	logs := captureProblemLogs(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := &fakeSigner{onSign: cancel, err: context.Canceled}

	rec := post(ctx, newTestAPI(t, s, true), uuid.New(), requestBody("image", "image/webp", 1000))

	if rec.Code != statusClientClosedRequest {
		t.Errorf("status = %d, want %d", rec.Code, statusClientClosedRequest)
	}
	if strings.Contains(logs.String(), `"msg":"error response"`) {
		t.Errorf("client cancel is logged as a server error: %s", logs.String())
	}
}

// TestOpenAPI_Responses は、返しうるエラーのステータスが OpenAPI に載り、返さない 422 が載らないことを確かめる。
func TestOpenAPI_Responses(t *testing.T) {
	op := newTestAPI(t, &fakeSigner{}, true).OpenAPI().Paths["/v1/uploads"].Post
	for _, s := range []string{"200", "400", "401", "403", "429", "500"} {
		if _, ok := op.Responses[s]; !ok {
			t.Errorf("responses has no %s", s)
		}
	}
	if _, ok := op.Responses["422"]; ok {
		t.Error("responses has 422, want none")
	}
}
