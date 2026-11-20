package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/chrom9103/air-drop/backend/internal/problem"
)

// testInternalSecret は、テストの共有の秘密鍵。本物の値ではない。
const testInternalSecret = "internal-test-secret"

// newInternalTestAPI は、本番（apiconfig.UseMiddleware）と同じく problem.Middleware の次に AuthenticateInternal を付け、
// 内部 API の /internal/cleanup（RequireInternal）、印を付け忘れた /internal/unmarked、ふつうの /open を持つ API を作る。
// called には、ハンドラーが呼ばれたパスを記録する。
func newInternalTestAPI(t *testing.T, secret string) (humatest.TestAPI, *[]string) {
	t.Helper()
	config := huma.DefaultConfig("test", "1.0.0")
	problem.Configure(&config)
	_, api := humatest.New(t, config)
	api.UseMiddleware(problem.Middleware)
	api.UseMiddleware(AuthenticateInternal(api, secret))
	var called []string
	handler := func(ctx context.Context, _ *struct{}) (*struct{}, error) {
		called = append(called, "handler")
		return nil, nil
	}
	huma.Register(api, RequireInternal(huma.Operation{
		OperationID: "internal-cleanup",
		Method:      http.MethodPost,
		Path:        "/internal/cleanup",
	}), handler)
	huma.Register(api, huma.Operation{
		OperationID: "internal-unmarked",
		Method:      http.MethodPost,
		Path:        "/internal/unmarked",
	}, handler)
	huma.Register(api, huma.Operation{
		OperationID: "open",
		Method:      http.MethodGet,
		Path:        "/open",
	}, handler)
	return api, &called
}

// sendInternal は、authorization（空なら付けない）を付けて method path を送る。
func sendInternal(api humatest.TestAPI, method, path, authorization string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	rec := httptest.NewRecorder()
	api.Adapter().ServeHTTP(rec, req)
	return rec
}

// TestAuthenticateInternal_ValidSecret は、正しい秘密鍵の Bearer なら、ハンドラーまで進むことを確かめる。
func TestAuthenticateInternal_ValidSecret(t *testing.T) {
	for _, path := range []string{"/internal/cleanup", "/internal/unmarked"} {
		t.Run(path, func(t *testing.T) {
			api, called := newInternalTestAPI(t, testInternalSecret)
			rec := sendInternal(api, http.MethodPost, path, "Bearer "+testInternalSecret)
			if rec.Code >= 300 {
				t.Fatalf("status = %d, want 2xx: %s", rec.Code, rec.Body.String())
			}
			if len(*called) != 1 {
				t.Errorf("handler calls = %d, want 1", len(*called))
			}
		})
	}
}

// TestAuthenticateInternal_Rejects は、秘密鍵が正しくなければ、ハンドラーを呼ばずに 401 unauthorized で断り、
// レスポンスとログに秘密鍵も受け取った値も出さないことを確かめる。RequireInternal の印を付け忘れた /internal/... も同じ。
func TestAuthenticateInternal_Rejects(t *testing.T) {
	const sent = "sent-but-wrong-value"
	tests := []struct {
		name          string
		secret        string
		authorization string
	}{
		{"秘密鍵がない", testInternalSecret, ""},
		{"秘密鍵が違う", testInternalSecret, "Bearer " + sent},
		{"秘密鍵の前半だけ", testInternalSecret, "Bearer " + testInternalSecret[:5]},
		{"秘密鍵の後ろに余分な文字", testInternalSecret, "Bearer " + testInternalSecret + "x"},
		{"Bearer が付いていない", testInternalSecret, testInternalSecret},
		{"小文字の bearer", testInternalSecret, "bearer " + testInternalSecret},
		{"Bearer の後が空", testInternalSecret, "Bearer "},
		{"利用者の JWT", testInternalSecret, "Bearer eyJhbGciOiJFUzI1NiJ9.eyJzdWIiOiJ4In0.c2ln"},
		{"設定の秘密鍵が空なら、空の Bearer も通さない", "", "Bearer "},
		{"設定の秘密鍵が空なら、何を送っても通さない", "", "Bearer " + sent},
	}
	for _, tt := range tests {
		for _, path := range []string{"/internal/cleanup", "/internal/unmarked"} {
			t.Run(tt.name+path, func(t *testing.T) {
				var logs bytes.Buffer
				problem.SetLogger(slog.New(slog.NewJSONHandler(&logs, nil)))
				t.Cleanup(func() { problem.SetLogger(slog.New(slog.DiscardHandler)) })
				api, called := newInternalTestAPI(t, tt.secret)

				rec := sendInternal(api, http.MethodPost, path, tt.authorization)

				if rec.Code != http.StatusUnauthorized {
					t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
				}
				var body struct {
					Code string `json:"code"`
				}
				if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body.Code != string(problem.Unauthorized) {
					t.Errorf("code = %q (err %v), want %q", body.Code, err, problem.Unauthorized)
				}
				if len(*called) != 0 {
					t.Error("handler was called without the internal secret")
				}
				for name, out := range map[string]string{"body": rec.Body.String(), "logs": logs.String()} {
					for _, secret := range []string{testInternalSecret, sent} {
						if strings.Contains(out, secret) {
							t.Errorf("%s leaks %q: %s", name, secret, out)
						}
					}
				}
			})
		}
	}
}

// TestAuthenticateInternal_SkipsOtherOperations は、内部 API でない操作は、秘密鍵がなくても素通りすることを確かめる。
func TestAuthenticateInternal_SkipsOtherOperations(t *testing.T) {
	api, called := newInternalTestAPI(t, testInternalSecret)
	rec := sendInternal(api, http.MethodGet, "/open", "")
	if rec.Code >= 300 {
		t.Fatalf("status = %d, want 2xx: %s", rec.Code, rec.Body.String())
	}
	if len(*called) != 1 {
		t.Errorf("handler calls = %d, want 1", len(*called))
	}
}

// TestRequireInternal は、RequireInternal が OpenAPI から外し、利用者の JWT（Security）を受け付けず、401 を足し、
// 呼ぶ側の Errors と Metadata を書き換えないことを確かめる。
func TestRequireInternal(t *testing.T) {
	errs := []int{http.StatusInternalServerError}
	metadata := map[string]any{"other": 1}
	op := RequireInternal(huma.Operation{
		Errors:   errs,
		Metadata: metadata,
		Security: []map[string][]string{{SchemeName: {}}},
	})

	if !op.Hidden {
		t.Error("Hidden = false, want true")
	}
	if op.Security != nil || RequiresAuth(&op) {
		t.Errorf("Security = %v, want none", op.Security)
	}
	if !slices.Equal(op.Errors, []int{http.StatusInternalServerError, http.StatusUnauthorized}) {
		t.Errorf("Errors = %v, want [500 401]", op.Errors)
	}
	if !isInternal(&op) || op.Metadata["other"] != 1 {
		t.Errorf("Metadata = %v, want the internal mark and the existing value", op.Metadata)
	}
	if len(errs) != 1 || len(metadata) != 1 {
		t.Errorf("RequireInternal modified the caller's Errors %v or Metadata %v", errs, metadata)
	}

	api, _ := newInternalTestAPI(t, testInternalSecret)
	if _, ok := api.OpenAPI().Paths["/internal/cleanup"]; ok {
		t.Error("OpenAPI contains /internal/cleanup, want it hidden")
	}
}
