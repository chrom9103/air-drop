package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/chrom9103/air-drop/backend/internal/auth"
	"github.com/chrom9103/air-drop/backend/internal/database"
	"github.com/chrom9103/air-drop/backend/internal/location"
	"github.com/chrom9103/air-drop/backend/internal/logging"
	"github.com/chrom9103/air-drop/backend/internal/profile"
	"github.com/chrom9103/air-drop/backend/internal/storage"
)

// testOrigin は、テストで CORS を許可するフロントのオリジン。
const testOrigin = "https://air-drop-frontend.example.workers.dev"

// noProfiles は、呼ばれたらテストを失敗にする Profiles。認証のないルートが profiles に触れないことを確かめる。
type noProfiles struct{ t *testing.T }

func (n noProfiles) EnsureProfile(context.Context, uuid.UUID) (profile.Profile, error) {
	n.t.Error("EnsureProfile must not be called for routes without security")
	return profile.Profile{}, errors.New("noProfiles")
}

func (n noProfiles) AgreeGuidelines(context.Context, uuid.UUID) (profile.Profile, error) {
	n.t.Error("AgreeGuidelines must not be called for routes without security")
	return profile.Profile{}, errors.New("noProfiles")
}

func (n noProfiles) UpdateNickname(context.Context, uuid.UUID, string) (profile.Profile, error) {
	n.t.Error("UpdateNickname must not be called for routes without security")
	return profile.Profile{}, errors.New("noProfiles")
}

// noUploads は、呼ばれたらテストを失敗にする upload.Signer。
type noUploads struct{ t *testing.T }

func (n noUploads) SignUpload(context.Context, string) (storage.SignedURL, error) {
	n.t.Error("SignUpload must not be called for routes without security")
	return storage.SignedURL{}, errors.New("noUploads")
}

// newHandler は、テスト用に New を呼ぶ。ここのテストは認証のないルートだけを叩くので、
// トークンの検証や profiles の読み書きが呼ばれたら失敗にする。DB は使わない。
// 認証そのものは internal/auth のテストで確かめる。
func newHandler(t *testing.T, logger *slog.Logger) http.Handler {
	t.Helper()
	noVerify := auth.VerifierFunc(func(context.Context, string) (uuid.UUID, error) {
		t.Error("verifier must not be called for routes without security")
		return uuid.Nil, auth.ErrInvalidToken
	})
	return New(logger, noVerify, Deps{Profiles: noProfiles{t}, Storage: noUploads{t}}, Options{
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

// TestRegisterAll_RegistersEndpoints は、OpenAPI生成で使う共有登録処理に、各リソースのエンドポイントが含まれることを確かめる。
// OpenAPI の生成（cmd/openapi）と同じく、空の Deps で登録できることも確かめる（登録では依存を呼ばない）。
func TestRegisterAll_RegistersEndpoints(t *testing.T) {
	api := humachi.New(chi.NewRouter(), APIConfig())
	RegisterAll(api, Deps{})
	for _, path := range []string{"/health", "/v1/me", "/v1/me/guidelines-agreement", "/v1/uploads"} {
		if _, ok := api.OpenAPI().Paths[path]; !ok {
			t.Errorf("OpenAPI does not contain %s", path)
		}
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

// TestAPIConfig_DocumentsRequestErrorsAs400 は、APIConfig を使うと、入力の検証のエラーが
// OpenAPI に 422 ではなく 400 として載ることを確かめる（problem.DocumentRequestErrors を付けている）。
func TestAPIConfig_DocumentsRequestErrorsAs400(t *testing.T) {
	api := humachi.New(chi.NewRouter(), APIConfig())
	huma.Register(api, huma.Operation{
		OperationID: "post-test",
		Method:      http.MethodPost,
		Path:        "/test",
		Errors:      []int{http.StatusForbidden},
	}, func(context.Context, *struct{ Body struct{ Name string } }) (*struct{}, error) {
		return &struct{}{}, nil
	})
	responses := api.OpenAPI().Paths["/test"].Post.Responses
	if _, ok := responses["422"]; ok {
		t.Error("responses has 422, want none")
	}
	if _, ok := responses["400"]; !ok {
		t.Error("responses has no 400")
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

// failingProfiles は、EnsureProfile で onEnsure を呼び、err を返す Profiles。ほかの操作は noProfiles と同じ。
type failingProfiles struct {
	noProfiles
	onEnsure func()
	err      error
}

func (f failingProfiles) EnsureProfile(context.Context, uuid.UUID) (profile.Profile, error) {
	f.onEnsure()
	return profile.Profile{}, f.err
}

// TestNew_ServerErrorLogs は、New が problem.Middleware と problem.Transform を付けていて、
// 認証のミドルウェアの 5xx の原因のログが1回だけ出ること、クライアントの切断は 499 にして
// 5xx として記録しないことを確かめる（#154）。判定の細かい場合分けは internal/problem のテストで確かめる。
func TestNew_ServerErrorLogs(t *testing.T) {
	tests := []struct {
		name          string
		cancel        bool
		err           error
		wantStatus    int
		wantSeverity  string
		wantErrorLogs int
	}{
		{"DB のエラー", false, errors.New("connection refused"), http.StatusInternalServerError, "ERROR", 1},
		{"クライアントの切断", true, context.Canceled, 499, "WARNING", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			onEnsure := func() {}
			if tt.cancel {
				onEnsure = cancel
			}
			verifier := auth.VerifierFunc(func(context.Context, string) (uuid.UUID, error) { return uuid.New(), nil })
			h := New(logging.New(&buf, slog.LevelInfo), verifier, Deps{
				Profiles: failingProfiles{noProfiles: noProfiles{t}, onEnsure: onEnsure, err: tt.err},
				Storage:  noUploads{t},
			}, Options{RateLimitPerMinute: 60})

			req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/v1/me", nil)
			req.Header.Set("Authorization", "Bearer token")
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			// logging は Cloud Logging のキー（message・severity）で出す
			if got := strings.Count(buf.String(), `"message":"error response"`); got != tt.wantErrorLogs {
				t.Errorf("error response logs = %d, want %d: %s", got, tt.wantErrorLogs, buf.String())
			}
			var access map[string]any
			for line := range strings.Lines(buf.String()) {
				var entry map[string]any
				if err := json.Unmarshal([]byte(line), &entry); err == nil && entry["message"] == "request" {
					access = entry
				}
			}
			if access["status"] != float64(tt.wantStatus) || access["severity"] != tt.wantSeverity {
				t.Errorf("access log status/severity = %v/%v, want %d/%s", access["status"], access["severity"], tt.wantStatus, tt.wantSeverity)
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

// fullDeps は、すべてのフィールドを埋めた Deps。呼ばれることはないので、偽物でよい。
func fullDeps(t *testing.T) Deps {
	t.Helper()
	return Deps{
		DB:       noDB{},
		Profiles: noProfiles{t},
		Storage:  noUploads{t},
		Location: location.NewChecker(location.Config{}),
	}
}

// noDB は、Validate のテストで DB に入れる偽物。メソッドは呼ばない（呼ぶと埋め込んだ nil で panic する）。
type noDB struct{ database.DB }

// TestDeps_Validate は、必須の依存がすべてあれば nil を、足りなければ足りないフィールドの名前を含むエラーを返すことを確かめる。
func TestDeps_Validate(t *testing.T) {
	if err := fullDeps(t).Validate(); err != nil {
		t.Fatalf("Validate() = %v, want nil", err)
	}
	err := Deps{}.Validate()
	if err == nil {
		t.Fatal("Validate() on empty Deps = nil, want error")
	}
	for _, name := range []string{"DB", "Profiles", "Storage", "Location"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error %q does not mention %s", err, name)
		}
	}
}

// TestDeps_ValidateChecksEveryField は、Deps のどのフィールドが空でも Validate がエラーを返すことを、
// reflect でフィールドを1つずつ空にして確かめる。Deps にフィールドを足して Validate の確認を足し忘れると、このテストが失敗する。
func TestDeps_ValidateChecksEveryField(t *testing.T) {
	full := fullDeps(t)
	typ := reflect.TypeOf(full)
	for i := range typ.NumField() {
		field := typ.Field(i)
		if reflect.ValueOf(full).Field(i).IsZero() {
			t.Fatalf("fullDeps の %s が空です。fullDeps に値を入れてください", field.Name)
		}
		t.Run(field.Name, func(t *testing.T) {
			d := full
			v := reflect.ValueOf(&d).Elem().Field(i)
			v.Set(reflect.Zero(v.Type()))
			err := d.Validate()
			if err == nil {
				t.Fatalf("Validate() with empty %s = nil, want error（Validate に %s の確認を足してください）", field.Name, field.Name)
			}
			if !strings.Contains(err.Error(), field.Name) {
				t.Errorf("error %q does not mention %s", err, field.Name)
			}
		})
	}
}
