package storage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// テストで使う値。本物の値ではない。
const (
	testKey   = "sb_secret_storage-unit-test-key"
	testToken = "storage-unit-test-token"
	testPath  = "6f1c2b3a-0000-4000-8000-000000000001/a3b9c8d7-0000-4000-8000-0000000000ff.webp"
	testTTL   = 10 * time.Minute
)

var testNow = time.Date(2026, 11, 19, 3, 0, 0, 0, time.UTC)

// recorded は、偽の Storage が受けたリクエスト。
type recorded struct {
	Method string
	Path   string // エスケープを戻したパス
	Raw    string // エスケープされたままのパス
	APIKey string
	Auth   string
	Body   map[string]any
}

// fakeStorage は、Supabase Storage の代わりをする HTTP サーバー。
// handler が nil なら、Supabase と同じ形の成功の応答を返す。
type fakeStorage struct {
	t       *testing.T
	srv     *httptest.Server
	handler http.HandlerFunc

	mu   sync.Mutex
	reqs []recorded
}

func newFakeStorage(t *testing.T) *fakeStorage {
	t.Helper()
	f := &fakeStorage{t: t}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeStorage) client() *Client {
	return New(Config{
		SupabaseURL:    f.srv.URL + "/",
		ServiceRoleKey: testKey,
		SignedURLTTL:   testTTL,
		Now:            func() time.Time { return testNow },
	})
}

func (f *fakeStorage) requests() []recorded {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]recorded(nil), f.reqs...)
}

func (f *fakeStorage) serve(w http.ResponseWriter, r *http.Request) {
	rec := recorded{
		Method: r.Method,
		Path:   r.URL.Path,
		Raw:    r.URL.EscapedPath(),
		APIKey: r.Header.Get("apikey"),
		Auth:   r.Header.Get("Authorization"),
	}
	if b, _ := io.ReadAll(r.Body); len(b) > 0 {
		if err := json.Unmarshal(b, &rec.Body); err != nil {
			f.t.Errorf("リクエストの本文が JSON のオブジェクトではありません: %v", err)
		}
	}
	f.mu.Lock()
	f.reqs = append(f.reqs, rec)
	f.mu.Unlock()

	if f.handler != nil {
		f.handler(w, r)
		return
	}
	const prefix = "/storage/v1/object/"
	p := strings.TrimPrefix(r.URL.Path, prefix)
	switch {
	case r.Method == http.MethodPost && strings.HasPrefix(p, "upload/sign/"):
		writeJSON(w, http.StatusOK, map[string]string{
			"url":   "/object/" + p + "?token=" + testToken,
			"token": testToken,
		})
	case r.Method == http.MethodPost && p == "sign/"+Bucket:
		var out []map[string]any
		for _, v := range rec.Body["paths"].([]any) {
			out = append(out, map[string]any{
				"path": v, "signedURL": "/object/sign/" + Bucket + "/" + v.(string) + "?token=" + testToken, "error": nil,
			})
		}
		writeJSON(w, http.StatusOK, out)
	case r.Method == http.MethodPost && strings.HasPrefix(p, "sign/"):
		writeJSON(w, http.StatusOK, map[string]string{"signedURL": "/object/" + p + "?token=" + testToken})
	case r.Method == http.MethodDelete && p == Bucket:
		writeJSON(w, http.StatusOK, []any{})
	default:
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// checkAuth は、サービス権限のキーを apikey ヘッダーで送り、Authorization を付けていないことを確かめる。
func checkAuth(t *testing.T, r recorded) {
	t.Helper()
	if r.APIKey != testKey {
		t.Error("apikey ヘッダーにサービス権限のキーが付いていません")
	}
	if r.Auth != "" {
		t.Error("Authorization ヘッダーを付けています（JWT 以外は入れない）")
	}
}

// checkSecretFree は、エラーの文字列に、パス・トークン・キー・応答本文が含まれないことを確かめる。
func checkSecretFree(t *testing.T, err error, extra ...string) {
	t.Helper()
	if err == nil {
		t.Fatal("エラーが返りませんでした")
	}
	msg := err.Error()
	for _, s := range append([]string{testPath, testKey, testToken, "6f1c2b3a"}, extra...) {
		if strings.Contains(msg, s) {
			t.Errorf("エラーに秘密の値かパスが含まれています: %q", msg)
		}
	}
}

func TestSignUpload(t *testing.T) {
	f := newFakeStorage(t)
	got, err := f.client().SignUpload(t.Context(), testPath)
	if err != nil {
		t.Fatalf("SignUpload() error = %v", err)
	}
	want := f.srv.URL + "/storage/v1/object/upload/sign/" + Bucket + "/" + testPath + "?token=" + testToken
	if got.URL != want {
		t.Errorf("URL = %q, want %q", got.URL, want)
	}
	if !got.ExpiresAt.Equal(testNow.Add(testTTL)) {
		t.Errorf("ExpiresAt = %v, want %v", got.ExpiresAt, testNow.Add(testTTL))
	}
	reqs := f.requests()
	if len(reqs) != 1 {
		t.Fatalf("リクエストの数 = %d, want 1", len(reqs))
	}
	r := reqs[0]
	if r.Method != http.MethodPost || r.Path != "/storage/v1/object/upload/sign/"+Bucket+"/"+testPath {
		t.Errorf("リクエスト = %s %s", r.Method, r.Path)
	}
	checkAuth(t, r)
}

func TestSignRead(t *testing.T) {
	f := newFakeStorage(t)
	got, err := f.client().SignRead(t.Context(), testPath)
	if err != nil {
		t.Fatalf("SignRead() error = %v", err)
	}
	want := f.srv.URL + "/storage/v1/object/sign/" + Bucket + "/" + testPath + "?token=" + testToken
	if got.URL != want {
		t.Errorf("URL = %q, want %q", got.URL, want)
	}
	if !got.ExpiresAt.Equal(testNow.Add(testTTL)) {
		t.Errorf("ExpiresAt = %v, want %v", got.ExpiresAt, testNow.Add(testTTL))
	}
	r := f.requests()[0]
	if r.Method != http.MethodPost || r.Path != "/storage/v1/object/sign/"+Bucket+"/"+testPath {
		t.Errorf("リクエスト = %s %s", r.Method, r.Path)
	}
	if r.Body["expiresIn"] != float64(600) {
		t.Errorf("expiresIn = %v, want 600", r.Body["expiresIn"])
	}
	checkAuth(t, r)
}

// パスの各要素はエスケープし、/ は区切りのまま送る。
func TestSignRead_EscapesPath(t *testing.T) {
	f := newFakeStorage(t)
	if _, err := f.client().SignRead(t.Context(), "a b/c?d#e.webp"); err != nil {
		t.Fatalf("SignRead() error = %v", err)
	}
	r := f.requests()[0]
	if want := "/storage/v1/object/sign/" + Bucket + "/a%20b/c%3Fd%23e.webp"; r.Raw != want {
		t.Errorf("パス = %q, want %q", r.Raw, want)
	}
}

func TestSignReadMany(t *testing.T) {
	f := newFakeStorage(t)
	paths := []string{testPath, "6f1c2b3a-0000-4000-8000-000000000001/b0000000-0000-4000-8000-000000000000.ogg"}
	got, err := f.client().SignReadMany(t.Context(), paths)
	if err != nil {
		t.Fatalf("SignReadMany() error = %v", err)
	}
	if len(got) != len(paths) {
		t.Fatalf("len = %d, want %d", len(got), len(paths))
	}
	for _, p := range paths {
		s, ok := got[p]
		if !ok {
			t.Fatalf("パスの URL が返っていません")
		}
		if want := f.srv.URL + "/storage/v1/object/sign/" + Bucket + "/" + p + "?token=" + testToken; s.URL != want {
			t.Errorf("URL = %q, want %q", s.URL, want)
		}
		if !s.ExpiresAt.Equal(testNow.Add(testTTL)) {
			t.Errorf("ExpiresAt = %v, want %v", s.ExpiresAt, testNow.Add(testTTL))
		}
	}
	reqs := f.requests()
	if len(reqs) != 1 {
		t.Fatalf("リクエストの数 = %d, want 1（まとめて1回で頼む）", len(reqs))
	}
	r := reqs[0]
	if r.Method != http.MethodPost || r.Path != "/storage/v1/object/sign/"+Bucket {
		t.Errorf("リクエスト = %s %s", r.Method, r.Path)
	}
	if r.Body["expiresIn"] != float64(600) {
		t.Errorf("expiresIn = %v, want 600", r.Body["expiresIn"])
	}
	if fmt.Sprint(r.Body["paths"]) != fmt.Sprint([]any{paths[0], paths[1]}) {
		t.Errorf("paths = %v, want %v", r.Body["paths"], paths)
	}
	checkAuth(t, r)
}

func TestSignReadMany_Empty(t *testing.T) {
	f := newFakeStorage(t)
	got, err := f.client().SignReadMany(t.Context(), nil)
	if err != nil || len(got) != 0 {
		t.Fatalf("SignReadMany(nil) = %v, %v; want empty, nil", got, err)
	}
	if n := len(f.requests()); n != 0 {
		t.Errorf("空なのに Storage を %d 回呼びました", n)
	}
}

// 1つでも発行できなかったら（ファイルがないなど）、エラーにする。
func TestSignReadMany_ItemError(t *testing.T) {
	tests := map[string][]map[string]any{
		"error がある": {{"path": testPath, "signedURL": nil,
			"error": "Either the object does not exist or you do not have access to it: " + testPath}},
		"signedURL が null": {{"path": testPath, "signedURL": nil, "error": nil}},
		"パスが返らない":          {},
	}
	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFakeStorage(t)
			f.handler = func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, http.StatusOK, body) }
			_, err := f.client().SignReadMany(t.Context(), []string{testPath})
			checkSecretFree(t, err, "Either the object")
		})
	}
}

func TestDelete(t *testing.T) {
	f := newFakeStorage(t)
	paths := []string{testPath, "x/y.ogg"}
	if err := f.client().Delete(t.Context(), paths); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	reqs := f.requests()
	if len(reqs) != 1 {
		t.Fatalf("リクエストの数 = %d, want 1", len(reqs))
	}
	r := reqs[0]
	if r.Method != http.MethodDelete || r.Path != "/storage/v1/object/"+Bucket {
		t.Errorf("リクエスト = %s %s", r.Method, r.Path)
	}
	if fmt.Sprint(r.Body["prefixes"]) != fmt.Sprint([]any{paths[0], paths[1]}) {
		t.Errorf("prefixes = %v, want %v", r.Body["prefixes"], paths)
	}
	checkAuth(t, r)
}

func TestDelete_Empty(t *testing.T) {
	f := newFakeStorage(t)
	if err := f.client().Delete(t.Context(), nil); err != nil {
		t.Fatalf("Delete(nil) error = %v", err)
	}
	if n := len(f.requests()); n != 0 {
		t.Errorf("空なのに Storage を %d 回呼びました", n)
	}
}

// 1回の要求は最大 1000 件にし、それより多ければ分けて送る。
func TestDelete_Batches(t *testing.T) {
	f := newFakeStorage(t)
	paths := make([]string, maxDeleteBatch+1)
	for i := range paths {
		paths[i] = fmt.Sprintf("u/%d.webp", i)
	}
	if err := f.client().Delete(t.Context(), paths); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	reqs := f.requests()
	if len(reqs) != 2 {
		t.Fatalf("リクエストの数 = %d, want 2", len(reqs))
	}
	first, _ := reqs[0].Body["prefixes"].([]any)
	second, _ := reqs[1].Body["prefixes"].([]any)
	if len(first) != maxDeleteBatch || len(second) != 1 || second[0] != paths[maxDeleteBatch] {
		t.Errorf("分け方 = %d 件と %d 件, want %d 件と 1 件", len(first), len(second), maxDeleteBatch)
	}
}

// Storage が失敗を返したら、処理名とステータスだけのエラーを返す（応答本文は含めない）。
func TestErrors_Status(t *testing.T) {
	for _, status := range []int{http.StatusBadRequest, http.StatusUnauthorized, http.StatusInternalServerError} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			f := newFakeStorage(t)
			f.handler = func(w http.ResponseWriter, _ *http.Request) {
				writeJSON(w, status, map[string]string{"error": "boom", "message": "object " + testPath + " not found"})
			}
			c := f.client()
			calls := map[string]func() error{
				"SignUpload":   func() error { _, err := c.SignUpload(t.Context(), testPath); return err },
				"SignRead":     func() error { _, err := c.SignRead(t.Context(), testPath); return err },
				"SignReadMany": func() error { _, err := c.SignReadMany(t.Context(), []string{testPath}); return err },
				"Delete":       func() error { return c.Delete(t.Context(), []string{testPath}) },
			}
			for name, call := range calls {
				err := call()
				checkSecretFree(t, err, "boom", "not found")
				var se *StatusError
				if !errors.As(err, &se) || se.Status != status {
					t.Errorf("%s: エラー = %v, want StatusError(%d)", name, err, status)
				}
			}
		})
	}
}

// JSON でない応答や、想定と違う URL が返ったらエラーにする。
func TestErrors_UnexpectedResponse(t *testing.T) {
	tests := map[string]http.HandlerFunc{
		"JSON でない": func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("<html>" + testPath + "</html>"))
		},
		"URL が /object/ で始まらない": func(w http.ResponseWriter, _ *http.Request) {
			writeJSON(w, http.StatusOK, map[string]string{"url": "https://evil.example/" + testToken, "signedURL": "https://evil.example/" + testToken})
		},
		"URL が空": func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, http.StatusOK, map[string]string{}) },
	}
	for name, h := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFakeStorage(t)
			f.handler = h
			c := f.client()
			_, err := c.SignUpload(t.Context(), testPath)
			checkSecretFree(t, err, "evil.example", "<html>")
			_, err = c.SignRead(t.Context(), testPath)
			checkSecretFree(t, err, "evil.example", "<html>")
		})
	}
}

// つながらないときのエラーにも、URL（パス）を含めない。
func TestErrors_Transport(t *testing.T) {
	f := newFakeStorage(t)
	c := f.client()
	f.srv.Close()
	_, err := c.SignRead(t.Context(), testPath)
	checkSecretFree(t, err)
	err = c.Delete(t.Context(), []string{testPath})
	checkSecretFree(t, err)
}

// 取り消された context は、errors.Is で分かるまま返す（呼び出し側が中断として扱えるように）。
func TestErrors_ContextCanceled(t *testing.T) {
	f := newFakeStorage(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := f.client().SignRead(ctx, testPath)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("errors.Is(err, context.Canceled) = false, err = %v", err)
	}
	checkSecretFree(t, err)
}

// SignedURL を fmt や slog に渡しても、URL は出ない。
func TestSignedURL_Redacted(t *testing.T) {
	s := SignedURL{URL: "https://example.supabase.co/storage/v1/object/sign/x?token=" + testToken, ExpiresAt: testNow}
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	logger.Info("signed", "url", s)
	out := buf.String() + fmt.Sprint(s) + fmt.Sprintf("%v %+v %#v %s", s, s, s, s)
	if strings.Contains(out, testToken) || strings.Contains(out, "example.supabase.co") {
		t.Errorf("SignedURL の URL が出ています: %s", out)
	}
}
