package server

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/chrom9103/air-drop/backend/internal/auth"
	"github.com/chrom9103/air-drop/backend/internal/logging"
	"github.com/chrom9103/air-drop/backend/internal/profile"
)

// testOrigin は、テストで CORS を許可するフロントのオリジン。
const testOrigin = "https://air-drop-frontend.example.workers.dev"

// newHandler は、テスト用に New と同じ組み立て（assemble）を呼ぶ。ここのテストは認証のないルートだけを叩くので、
// トークンの検証が呼ばれたら失敗にする。認証そのものは internal/auth のテストで確かめる。
func newHandler(t *testing.T, logger *slog.Logger) http.Handler {
	t.Helper()
	noVerify := auth.VerifierFunc(func(context.Context, string) (uuid.UUID, error) {
		t.Error("verifier must not be called for routes without security")
		return uuid.Nil, auth.ErrInvalidToken
	})
	noProfiles := auth.ProfileEnsurerFunc(func(context.Context, uuid.UUID) (profile.Profile, error) {
		t.Error("profile ensurer must not be called for routes without security")
		return profile.Profile{}, nil
	})
	return assemble(logger, noVerify, noProfiles, profile.NewStore(nil), Options{
		CORSAllowedOrigins: []string{testOrigin},
		RateLimitPerMinute: 60,
	})
}

// TestNew_ServesHealth は、New が組み立てたハンドラーに /health が登録されていることを確かめる。
// レスポンスの中身は internal/health のテストで確かめる。
// /health は認証を宣言していないので、トークンなしで 200 を返す。
func TestNew_ServesHealth(t *testing.T) {
	h := newHandler(t, logging.New(&bytes.Buffer{}, slog.LevelInfo))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}

// TestRegisterAll_RegistersHealth は、OpenAPI生成で使う共有登録処理に /health が含まれることを確かめる。
func TestRegisterAll_RegistersHealth(t *testing.T) {
	api := humachi.New(chi.NewRouter(), APIConfig())
	RegisterAll(api, Deps{})
	if _, ok := api.OpenAPI().Paths["/health"]; !ok {
		t.Fatal("OpenAPI does not contain /health")
	}
}

// TestAPIConfig_DeclaresBearer は、OpenAPI に Bearer の JWT の認証方式が載ることを確かめる。
// フロントは、この宣言をもとに Authorization ヘッダーを付ける。
func TestAPIConfig_DeclaresBearer(t *testing.T) {
	api := humachi.New(chi.NewRouter(), APIConfig())
	scheme, ok := api.OpenAPI().Components.SecuritySchemes[auth.SchemeName]
	if !ok {
		t.Fatalf("OpenAPI does not declare the %q security scheme", auth.SchemeName)
	}
	if scheme.Type != "http" || scheme.Scheme != "bearer" {
		t.Errorf("security scheme = %s/%s, want http/bearer", scheme.Type, scheme.Scheme)
	}
}

// TestNew_ErrorsOutsideHuma は、Huma のルートの外で起きたエラーも、Huma と同じ RFC 9457 の形式で、
// code を付けて返すことを確かめる。
func TestNew_ErrorsOutsideHuma(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		wantStatus int
		wantCode   string
	}{
		{"どのルートにも当たらない", "/no-such-path", http.StatusNotFound, "not_found"},
		{"ハンドラーが panic した", "/panic", http.StatusInternalServerError, "internal_error"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHandler(t, logging.New(&bytes.Buffer{}, slog.LevelInfo))
			// panic するルートは本番にないので、テストで足す。
			h.(chi.Router).Get("/panic", func(http.ResponseWriter, *http.Request) { panic("test") })

			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
				t.Errorf("Content-Type = %q, want application/problem+json", ct)
			}
			var body struct {
				Status int    `json:"status"`
				Code   string `json:"code"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("body is not JSON: %q", rec.Body.String())
			}
			if body.Status != tt.wantStatus {
				t.Errorf("body.status = %d, want %d", body.Status, tt.wantStatus)
			}
			if body.Code != tt.wantCode {
				t.Errorf("body.code = %q, want %q", body.Code, tt.wantCode)
			}
		})
	}
}

// TestNew_AccessLog は、アクセスログが chi の層に付いていることを確かめる。
// Huma に登録したルートではパターンが出て、どのルートにも当たらないリクエストも記録される。
// アクセスログで出してよい項目は internal/middleware のテストで確かめる。
func TestNew_AccessLog(t *testing.T) {
	tests := []struct {
		name       string
		path       string
		wantRoute  string
		wantStatus int
	}{
		{"Huma に登録したルート", "/health", "/health", http.StatusOK},
		{"どのルートにも当たらない", "/no-such-path", "", http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			h := newHandler(t, logging.New(&buf, slog.LevelInfo))

			h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, tt.path, nil))

			var got map[string]any
			if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
				t.Fatalf("access log is not a single JSON line: %q", buf.String())
			}
			if got["route"] != tt.wantRoute {
				t.Errorf("route = %v, want %q", got["route"], tt.wantRoute)
			}
			if got["status"] != float64(tt.wantStatus) {
				t.Errorf("status = %v, want %d", got["status"], tt.wantStatus)
			}
		})
	}
}

// TestNew_CORSPreflight は、New が CORS を Huma より前に付け、許可したオリジンのプリフライトに
// Huma の 404・405 ではなく許可のヘッダーで応答することを確かめる。中身は internal/middleware のテストで確かめる。
func TestNew_CORSPreflight(t *testing.T) {
	h := newHandler(t, logging.New(&bytes.Buffer{}, slog.LevelInfo))

	r := httptest.NewRequest(http.MethodOptions, "/health", nil)
	r.Header.Set("Origin", testOrigin)
	r.Header.Set("Access-Control-Request-Method", http.MethodGet)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)

	if rec.Code < 200 || rec.Code > 299 {
		t.Errorf("status = %d, want 2xx", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != testOrigin {
		t.Errorf("Access-Control-Allow-Origin = %q, want %q", got, testOrigin)
	}
}

// TestNew_CORSOnHealth は、許可したオリジンからの GET /health に Access-Control-Allow-Origin が付くことを確かめる。
func TestNew_CORSOnHealth(t *testing.T) {
	h := newHandler(t, logging.New(&bytes.Buffer{}, slog.LevelInfo))

	r := httptest.NewRequest(http.MethodGet, "/health", nil)
	r.Header.Set("Origin", testOrigin)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != testOrigin {
		t.Errorf("Access-Control-Allow-Origin = %q, want %q", got, testOrigin)
	}
}

// TestNew_RateLimitsBeforeProfile は、レート制限がトークンの確認の後、profiles の行の読み込みと認可の確認の前にあることを確かめる。
// ガイドラインに未同意の利用者が同意の要るエンドポイントを続けて呼ぶと、403 guidelines_required も上限に数え、
// 上限を超えたら profiles の行を読まずに 429 を返す。
func TestNew_RateLimitsBeforeProfile(t *testing.T) {
	const limit = 2
	verifier := auth.VerifierFunc(func(_ context.Context, token string) (uuid.UUID, error) {
		return uuid.Parse(token)
	})
	ensured := 0
	profiles := auth.ProfileEnsurerFunc(func(_ context.Context, id uuid.UUID) (profile.Profile, error) {
		ensured++
		return profile.Profile{ID: id, Role: profile.RoleUser}, nil // 未同意
	})
	h := assemble(logging.New(&bytes.Buffer{}, slog.LevelInfo), verifier, profiles, profile.NewStore(nil), Options{RateLimitPerMinute: limit})
	user := uuid.New()

	patch := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPatch, "/v1/me", strings.NewReader(`{"nickname":"a"}`))
		req.Header.Set("Authorization", "Bearer "+user.String())
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	for i := range limit {
		if rec := patch(); rec.Code != http.StatusForbidden {
			t.Fatalf("request %d: status = %d, want %d", i+1, rec.Code, http.StatusForbidden)
		}
	}
	if rec := patch(); rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusTooManyRequests)
	}
	if ensured != limit {
		t.Errorf("EnsureProfile calls = %d, want %d (not called after the limit)", ensured, limit)
	}
}
