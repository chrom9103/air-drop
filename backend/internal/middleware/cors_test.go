package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

const (
	allowedOrigin = "https://air-drop-frontend.example.workers.dev"
	otherOrigin   = "https://evil.example.workers.dev"
)

// newCORSHandler は、CORS の後ろに、呼ばれたら 200 を返すハンドラーを付ける。
// called は、後ろのハンドラーまで届いたかを記録する。
func newCORSHandler(called *bool) http.Handler {
	return CORS([]string{allowedOrigin})(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		*called = true
		w.WriteHeader(http.StatusOK)
	}))
}

func preflight(origin, method, headers string) *http.Request {
	r := httptest.NewRequest(http.MethodOptions, "/v1/me", nil)
	r.Header.Set("Origin", origin)
	r.Header.Set("Access-Control-Request-Method", method)
	if headers != "" {
		r.Header.Set("Access-Control-Request-Headers", headers)
	}
	return r
}

// TestCORS_PreflightAllowedOrigin は、許可したオリジンのプリフライトに、許可のヘッダーを返すことを確かめる。
// プリフライトは後ろのハンドラーに渡さない（Huma の 405 にしない）。
func TestCORS_PreflightAllowedOrigin(t *testing.T) {
	var called bool
	rec := httptest.NewRecorder()
	newCORSHandler(&called).ServeHTTP(rec, preflight(allowedOrigin, http.MethodPatch, "authorization,content-type"))

	if called {
		t.Error("preflight reached the next handler")
	}
	if rec.Code < 200 || rec.Code > 299 {
		t.Errorf("status = %d, want 2xx", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != allowedOrigin {
		t.Errorf("Access-Control-Allow-Origin = %q, want %q", got, allowedOrigin)
	}
	if got := rec.Header().Get("Access-Control-Allow-Methods"); got != http.MethodPatch {
		t.Errorf("Access-Control-Allow-Methods = %q, want %q", got, http.MethodPatch)
	}
	if got := rec.Header().Get("Access-Control-Allow-Headers"); got == "" {
		t.Error("Access-Control-Allow-Headers is empty")
	}
	if got := rec.Header().Get("Access-Control-Allow-Credentials"); got != "" {
		t.Errorf("Access-Control-Allow-Credentials = %q, want empty", got)
	}
	if got := rec.Header().Get("Access-Control-Max-Age"); got != "600" {
		t.Errorf("Access-Control-Max-Age = %q, want 600", got)
	}
}

// TestCORS_PreflightRejected は、許可しないオリジン・メソッド・ヘッダーのプリフライトに、許可のヘッダーを返さないことを確かめる。
func TestCORS_PreflightRejected(t *testing.T) {
	tests := []struct {
		name string
		req  *http.Request
	}{
		{"別のオリジン", preflight(otherOrigin, http.MethodGet, "authorization")},
		{"許可しないメソッド", preflight(allowedOrigin, http.MethodPut, "")},
		{"許可しないヘッダー", preflight(allowedOrigin, http.MethodGet, "x-custom")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var called bool
			rec := httptest.NewRecorder()
			newCORSHandler(&called).ServeHTTP(rec, tt.req)
			if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
				t.Errorf("Access-Control-Allow-Origin = %q, want empty", got)
			}
		})
	}
}

// TestCORS_ActualRequest は、本番のリクエストを後ろのハンドラーに渡し、
// 許可したオリジンにだけ Access-Control-Allow-Origin を付けることを確かめる。
func TestCORS_ActualRequest(t *testing.T) {
	tests := []struct {
		name   string
		origin string
		want   string
	}{
		{"許可したオリジン", allowedOrigin, allowedOrigin},
		{"別のオリジン", otherOrigin, ""},
		{"オリジンなし（curl など）", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var called bool
			r := httptest.NewRequest(http.MethodGet, "/health", nil)
			if tt.origin != "" {
				r.Header.Set("Origin", tt.origin)
			}
			rec := httptest.NewRecorder()
			newCORSHandler(&called).ServeHTTP(rec, r)
			if !called {
				t.Error("request did not reach the next handler")
			}
			if got := rec.Header().Get("Access-Control-Allow-Origin"); got != tt.want {
				t.Errorf("Access-Control-Allow-Origin = %q, want %q", got, tt.want)
			}
			if tt.want != "" {
				if got := rec.Header().Get("Access-Control-Expose-Headers"); got != "Retry-After" {
					t.Errorf("Access-Control-Expose-Headers = %q, want Retry-After", got)
				}
			}
		})
	}
}

// TestCORS_NoWildcard は、許可するオリジンが空のときや "*" を含むときに、どのオリジンも許可しないことを確かめる。
// go-chi/cors はこれらを「すべて許可」と扱うので、その既定に頼っていないことを確かめる。
func TestCORS_NoWildcard(t *testing.T) {
	for name, origins := range map[string][]string{"空": nil, "*": {"*"}} {
		t.Run(name, func(t *testing.T) {
			h := CORS(origins)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, preflight(allowedOrigin, http.MethodGet, ""))
			if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
				t.Errorf("Access-Control-Allow-Origin = %q, want empty", got)
			}
		})
	}
}
