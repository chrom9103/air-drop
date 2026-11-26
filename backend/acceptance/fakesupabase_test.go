//go:build acceptance

package acceptance

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
)

// 偽の Supabase が署名付き URL に付けるトークン。ログに出ていないかを確かめるのにも使う。
const (
	fakeUploadToken = "fake-upload-token-for-acceptance"
	fakeReadToken   = "fake-read-token-for-acceptance"
)

// storageBucket は、画像・音声を置く非公開バケット（docs/db.md の Storage）。
const storageBucket = "drops"

// fakeSupabase は、テストの中で Supabase の代わりをする HTTP サーバー。
// Storage と Auth の管理 API はロールバックできないので、本物の Supabase には送らない。
//
// 受けるのは次のエンドポイント（Supabase の REST API の形。推定を含むので、実装で別の形を使うなら合わせて直す）。
//   - GET    /auth/v1/.well-known/jwks.json             testutil.Issuer の公開鍵
//   - DELETE /auth/v1/admin/users/{id}                   利用者の削除。テストのトランザクションで auth.users の行を消す
//   - POST   /storage/v1/object/upload/sign/drops/{path} アップロード用の署名付き URL
//   - POST   /storage/v1/object/sign/drops/{path}        読み取り用の署名付き URL
//   - POST   /storage/v1/object/sign/drops               読み取り用の署名付き URL（まとめて）
//   - DELETE /storage/v1/object/drops                    ファイルの削除（本文は {"prefixes": [...]}）
//
// それ以外のリクエストは 404 を返し、テストのログに出す（実装が別の API を使っていると分かるように）。
type fakeSupabase struct {
	t   *testing.T
	h   *harness
	srv *httptest.Server

	mu             sync.Mutex
	jwks           []byte
	uploadSigned   []string // アップロード用の署名付き URL を発行したパス
	readSigned     []string // 読み取り用の署名付き URL を発行したパス
	deletedObjects []string // 削除したファイルのパス
	deletedUsers   []string // 削除した利用者の ID
}

func newFakeSupabase(t *testing.T, h *harness) *fakeSupabase {
	t.Helper()
	f := &fakeSupabase{t: t, h: h}
	f.jwks = fetchJWKS(t, h.issuer.JWKSURL())

	mux := http.NewServeMux()
	mux.HandleFunc("GET /auth/v1/.well-known/jwks.json", f.serveJWKS)
	mux.HandleFunc("DELETE /auth/v1/admin/users/{id}", f.deleteUser)
	mux.HandleFunc("POST /storage/v1/object/upload/sign/"+storageBucket+"/{path...}", f.signUpload)
	mux.HandleFunc("POST /storage/v1/object/sign/"+storageBucket+"/{path...}", f.signRead)
	mux.HandleFunc("POST /storage/v1/object/sign/"+storageBucket, f.signReadMany)
	mux.HandleFunc("DELETE /storage/v1/object/"+storageBucket, f.deleteObjects)
	mux.HandleFunc("/", f.unexpected)

	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

// URL は、SUPABASE_URL の代わりに使う URL を返す。
func (f *fakeSupabase) URL() string { return f.srv.URL }

// StorageURL は、Storage の署名付き URL が始まる部分を返す。
func (f *fakeSupabase) StorageURL() string { return f.srv.URL + "/storage/v1/object/" }

func (f *fakeSupabase) UploadSigned() []string { return f.snapshot(&f.uploadSigned) }
func (f *fakeSupabase) ReadSigned() []string   { return f.snapshot(&f.readSigned) }
func (f *fakeSupabase) DeletedObjects() []string {
	return f.snapshot(&f.deletedObjects)
}
func (f *fakeSupabase) DeletedUsers() []string { return f.snapshot(&f.deletedUsers) }

func (f *fakeSupabase) snapshot(s *[]string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(*s)
}

func (f *fakeSupabase) record(s *[]string, values ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	*s = append(*s, values...)
}

func (f *fakeSupabase) serveJWKS(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(f.jwks)
}

// checkServiceKey は、サービス権限のキーが付いているかを確かめる。
// 新しい形式の secret key は apikey ヘッダーで送る（Authorization: Bearer でもよい）。
func (f *fakeSupabase) checkServiceKey(w http.ResponseWriter, r *http.Request) bool {
	if r.Header.Get("apikey") == testServiceRoleKey ||
		r.Header.Get("Authorization") == "Bearer "+testServiceRoleKey {
		return true
	}
	f.t.Logf("偽の Supabase: %s %s にサービス権限のキーが付いていません", r.Method, r.URL.Path)
	writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
	return false
}

func (f *fakeSupabase) deleteUser(w http.ResponseWriter, r *http.Request) {
	if !f.checkServiceKey(w, r) {
		return
	}
	id := r.PathValue("id")
	// 本物の Supabase と同じく auth.users の行を消し、連鎖削除でその人のデータを消す。
	// ハンドラーは偽の Supabase の応答を待っている間 DB を使わないので、同じトランザクションで消せる。
	tag, err := f.h.tx.Exec(context.Background(), `delete from auth.users where id = $1::uuid`, id)
	if err != nil {
		f.t.Errorf("偽の Supabase: auth.users の削除に失敗しました: %v", err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal"})
		return
	}
	if tag.RowsAffected() == 0 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "user_not_found"})
		return
	}
	f.record(&f.deletedUsers, id)
	writeJSON(w, http.StatusOK, map[string]any{})
}

func (f *fakeSupabase) signUpload(w http.ResponseWriter, r *http.Request) {
	if !f.checkServiceKey(w, r) {
		return
	}
	path := r.PathValue("path")
	f.record(&f.uploadSigned, path)
	writeJSON(w, http.StatusOK, map[string]string{
		"url":   "/object/upload/sign/" + storageBucket + "/" + path + "?token=" + fakeUploadToken,
		"token": fakeUploadToken,
	})
}

func (f *fakeSupabase) signRead(w http.ResponseWriter, r *http.Request) {
	if !f.checkServiceKey(w, r) {
		return
	}
	path := r.PathValue("path")
	f.record(&f.readSigned, path)
	writeJSON(w, http.StatusOK, map[string]string{
		"signedURL": "/object/sign/" + storageBucket + "/" + path + "?token=" + fakeReadToken,
	})
}

func (f *fakeSupabase) signReadMany(w http.ResponseWriter, r *http.Request) {
	if !f.checkServiceKey(w, r) {
		return
	}
	var req struct {
		Paths []string `json:"paths"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_json"})
		return
	}
	f.record(&f.readSigned, req.Paths...)
	out := make([]map[string]any, 0, len(req.Paths))
	for _, p := range req.Paths {
		out = append(out, map[string]any{
			"path":      p,
			"signedURL": "/object/sign/" + storageBucket + "/" + p + "?token=" + fakeReadToken,
			"error":     nil,
		})
	}
	writeJSON(w, http.StatusOK, out)
}

func (f *fakeSupabase) deleteObjects(w http.ResponseWriter, r *http.Request) {
	if !f.checkServiceKey(w, r) {
		return
	}
	var req struct {
		Prefixes []string `json:"prefixes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_json"})
		return
	}
	f.record(&f.deletedObjects, req.Prefixes...)
	out := make([]map[string]string, 0, len(req.Prefixes))
	for _, p := range req.Prefixes {
		out = append(out, map[string]string{"name": p, "bucket_id": storageBucket})
	}
	writeJSON(w, http.StatusOK, out)
}

func (f *fakeSupabase) unexpected(w http.ResponseWriter, r *http.Request) {
	f.t.Logf("偽の Supabase: 想定していないリクエスト %s %s（fakesupabase_test.go に足すか、実装を見直す）", r.Method, r.URL.Path)
	writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// fetchJWKS は、testutil.Issuer が配る JWKS を取ってくる。
func fetchJWKS(t *testing.T, url string) []byte {
	t.Helper()
	resp, err := http.Get(url) //nolint:noctx // テスト用のローカルのサーバー
	if err != nil {
		t.Fatalf("テスト用の JWKS を取れません: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("テスト用の JWKS を読めません（status = %d）: %v", resp.StatusCode, err)
	}
	return b
}
