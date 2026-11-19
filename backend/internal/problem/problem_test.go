package problem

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

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"
)

// TestCodeStatus は、各コードの HTTP ステータスが docs/api/README.md §5 の表と一致することを確かめる。
// 表の値を書き写して比べるので、statuses の書き間違いを見つけられる。
func TestCodeStatus(t *testing.T) {
	tests := []struct {
		code       Code
		wantStatus int
	}{
		{InvalidRequest, http.StatusBadRequest},
		{Unauthorized, http.StatusUnauthorized},
		{GuidelinesRequired, http.StatusForbidden},
		{NicknameRequired, http.StatusForbidden},
		{Suspended, http.StatusForbidden},
		{Forbidden, http.StatusForbidden},
		{NotFound, http.StatusNotFound},
		{TankNotFull, http.StatusConflict},
		{LowAccuracy, http.StatusUnprocessableEntity},
		{OutOfCampus, http.StatusUnprocessableEntity},
		{OutOfRange, http.StatusUnprocessableEntity},
		{PositionRejected, http.StatusUnprocessableEntity},
		{RateLimited, http.StatusTooManyRequests},
		{InternalError, http.StatusInternalServerError},
	}
	for _, tt := range tests {
		t.Run(string(tt.code), func(t *testing.T) {
			if got := tt.code.Status(); got != tt.wantStatus {
				t.Errorf("Status() = %d, want %d", got, tt.wantStatus)
			}
		})
	}
}

// TestCodeStatus_Unknown は、表にないコードが 500 になることを確かめる。
func TestCodeStatus_Unknown(t *testing.T) {
	if got := Code("no_such_code").Status(); got != http.StatusInternalServerError {
		t.Errorf("Status() = %d, want %d", got, http.StatusInternalServerError)
	}
}

// serveErr は、op が err を返すハンドラーを登録し、そのレスポンスを返す。
func serveErr(t *testing.T, err error) *httptest.ResponseRecorder {
	t.Helper()
	_, api := humatest.New(t, huma.DefaultConfig("test", "1.0.0"))
	huma.Register(api, huma.Operation{
		OperationID: "fail",
		Method:      http.MethodGet,
		Path:        "/fail",
	}, func(context.Context, *struct{}) (*struct{}, error) {
		return nil, err
	})
	return api.Get("/fail")
}

// decodeProblem は、レスポンスの本文を RFC 9457 の形として読む。
func decodeProblem(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Errorf("Content-Type = %q, want application/problem+json", ct)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not JSON: %q", rec.Body.String())
	}
	return body
}

// TestNew_BodyHasCode は、New で作ったエラーのレスポンスに code とステータスが入ることを確かめる。
func TestNew_BodyHasCode(t *testing.T) {
	codes := []Code{
		InvalidRequest, Unauthorized, GuidelinesRequired, NicknameRequired, Suspended,
		Forbidden, NotFound, TankNotFull, LowAccuracy, OutOfCampus, OutOfRange,
		PositionRejected, RateLimited, InternalError,
	}
	for _, c := range codes {
		t.Run(string(c), func(t *testing.T) {
			rec := serveErr(t, New(c, "developer detail"))

			if rec.Code != c.Status() {
				t.Errorf("status = %d, want %d", rec.Code, c.Status())
			}
			body := decodeProblem(t, rec)
			if body["code"] != string(c) {
				t.Errorf("body.code = %v, want %q", body["code"], c)
			}
			if body["status"] != float64(c.Status()) {
				t.Errorf("body.status = %v, want %d", body["status"], c.Status())
			}
			if body["detail"] != "developer detail" {
				t.Errorf("body.detail = %v, want %q", body["detail"], "developer detail")
			}
			if _, ok := body["errors"]; ok {
				t.Errorf("body has errors %v, want none", body["errors"])
			}
		})
	}
}

// TestNew_DoesNotExposeErrorDetails は、ステータスにかかわらず
// HumaのErrorDetailや入力値をレスポンスに含めないことを確かめる（#112）。
func TestNew_DoesNotExposeErrorDetails(t *testing.T) {
	const (
		message = "invalid private-input-731"
		value   = "private-value-942"
	)
	tests := []struct {
		name       string
		statusCode int
		wantDetail string
		newErr     func(*huma.ErrorDetail) error
	}{
		{"4xx bad request", http.StatusBadRequest, "request could not be processed", func(detail *huma.ErrorDetail) error {
			return New(InvalidRequest, "request could not be processed", detail)
		}},
		{"4xx Huma validation", http.StatusUnprocessableEntity, "validation failed", func(detail *huma.ErrorDetail) error {
			return huma.Error422UnprocessableEntity("validation failed", detail)
		}},
		{"5xx internal error", http.StatusInternalServerError, "request could not be processed", func(detail *huma.ErrorDetail) error {
			return New(InternalError, "request could not be processed", detail)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.newErr(&huma.ErrorDetail{
				Message:  message,
				Location: "body.nickname",
				Value:    value,
			})
			rec := serveErr(t, err)
			if rec.Code != tt.statusCode {
				t.Fatalf("status = %d, want %d", rec.Code, tt.statusCode)
			}
			body := decodeProblem(t, rec)
			if body["detail"] != tt.wantDetail {
				t.Errorf("body.detail = %v, want fixed detail", body["detail"])
			}
			if _, ok := body["errors"]; ok {
				t.Errorf("body has errors %v, want none", body["errors"])
			}
			for _, secret := range []string{message, "private-input-731", "private-value-942", "body.nickname"} {
				if strings.Contains(rec.Body.String(), secret) {
					t.Errorf("body leaks %q", secret)
				}
			}
		})
	}
}

// TestOpenAPI_ErrorSchemaMatchesResponse は、OpenAPIにErrorDetailや
// 組み込み型と衝突するErrorスキーマを含めないことを確かめる（#112）。
func TestOpenAPI_ErrorSchemaMatchesResponse(t *testing.T) {
	_, api := humatest.New(t, huma.DefaultConfig("test", "1.0.0"))
	huma.Register(api, huma.Operation{
		OperationID: "get-test",
		Method:      http.MethodGet,
		Path:        "/test",
	}, func(context.Context, *struct{}) (*struct{}, error) { return &struct{}{}, nil })

	spec, err := api.OpenAPI().MarshalJSON()
	if err != nil {
		t.Fatalf("marshal OpenAPI: %v", err)
	}
	var document struct {
		Components struct {
			Schemas map[string]json.RawMessage `json:"schemas"`
		} `json:"components"`
	}
	if err := json.Unmarshal(spec, &document); err != nil {
		t.Fatalf("decode OpenAPI: %v", err)
	}
	if _, ok := document.Components.Schemas["Error"]; ok {
		t.Fatal("OpenAPI contains conflicting Error schema")
	}
	if _, ok := document.Components.Schemas["ErrorDetail"]; ok {
		t.Fatal("OpenAPI contains ErrorDetail schema")
	}
	apiErrorSchemaJSON, ok := document.Components.Schemas["ApiError"]
	if !ok {
		t.Fatal("OpenAPI does not contain ApiError schema")
	}
	var apiErrorSchema map[string]any
	if err := json.Unmarshal(apiErrorSchemaJSON, &apiErrorSchema); err != nil {
		t.Fatalf("decode ApiError schema: %v", err)
	}
	properties, ok := apiErrorSchema["properties"].(map[string]any)
	if !ok {
		t.Fatal("ApiError schema has no properties")
	}
	if _, ok := properties["errors"]; ok {
		t.Fatal("ApiError schema exposes errors")
	}
}

// TestWrite は、Huma の外で書くエラーも、code 付きの RFC 9457 の形式になることを確かめる。
func TestWrite(t *testing.T) {
	rec := httptest.NewRecorder()
	Write(rec, InternalError, "internal server error")

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	body := decodeProblem(t, rec)
	if body["code"] != "internal_error" {
		t.Errorf("body.code = %v, want %q", body["code"], "internal_error")
	}
	if body["status"] != float64(http.StatusInternalServerError) {
		t.Errorf("body.status = %v, want %d", body["status"], http.StatusInternalServerError)
	}
	if body["detail"] != "internal server error" {
		t.Errorf("body.detail = %v, want %q", body["detail"], "internal server error")
	}
}

// TestHumaDefaultCode は、Huma の標準のエラー関数で作ったエラーにも、ステータスに対応するコードが付くことを確かめる。
func TestHumaDefaultCode(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		wantCode string
	}{
		{"400", huma.Error400BadRequest("bad"), "invalid_request"},
		{"401", huma.Error401Unauthorized("unauthorized"), "unauthorized"},
		{"403", huma.Error403Forbidden("forbidden"), "forbidden"},
		{"404", huma.Error404NotFound("missing"), "not_found"},
		{"429", huma.Error429TooManyRequests("slow down"), "rate_limited"},
		{"500", huma.Error500InternalServerError("boom"), "internal_error"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := decodeProblem(t, serveErr(t, tt.err))
			if body["code"] != tt.wantCode {
				t.Errorf("body.code = %v, want %q", body["code"], tt.wantCode)
			}
		})
	}
}

// TestHumaInternalError_HidesMessage は、ハンドラーが普通のエラーを返したときに、
// 500 のレスポンスにエラーの文言が出ず、ログには型名だけが出ることを確かめる（#91）。
// 文言には座標のような値が入りうるので、レスポンスにもログにも値が出ないことを見る。
func TestHumaInternalError_HidesMessage(t *testing.T) {
	var buf bytes.Buffer
	SetLogger(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { SetLogger(slog.New(slog.DiscardHandler)) })

	rec := serveErr(t, errors.New("pq: duplicate key (lat)=(35.5)"))

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	body := decodeProblem(t, rec)
	if body["code"] != "internal_error" {
		t.Errorf("body.code = %v, want %q", body["code"], "internal_error")
	}
	if _, ok := body["errors"]; ok {
		t.Errorf("body has errors %v, want none", body["errors"])
	}
	if strings.Contains(rec.Body.String(), "35.5") || strings.Contains(rec.Body.String(), "duplicate") {
		t.Errorf("body leaks the error message: %q", rec.Body.String())
	}
	if !strings.Contains(buf.String(), "*errors.errorString") {
		t.Errorf("log does not have the error type: %q", buf.String())
	}
	if strings.Contains(buf.String(), "35.5") {
		t.Errorf("log leaks the error message: %q", buf.String())
	}
}

// TestHumaNoDefaultCode は、コードを決めないステータス（405 と 422）には code を付けないことを確かめる。
// 422 は位置の失敗と入力の検証の両方に使われるので、標準では決められない。
func TestHumaNoDefaultCode(t *testing.T) {
	tests := []struct {
		name string
		err  error
	}{
		{"405", huma.Error405MethodNotAllowed("method")},
		{"422", huma.Error422UnprocessableEntity("validation failed")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := decodeProblem(t, serveErr(t, tt.err))
			if _, ok := body["code"]; ok {
				t.Errorf("body has code %v, want none", body["code"])
			}
		})
	}
}

// TestWriteHuma は、Huma のミドルウェアの中から、ステータスが同じでも code を区別して書けることを確かめる。
func TestWriteHuma(t *testing.T) {
	_, api := humatest.New(t, huma.DefaultConfig("test", "1.0.0"))
	api.UseMiddleware(func(ctx huma.Context, _ func(huma.Context)) {
		WriteHuma(api, ctx, GuidelinesRequired, "guidelines agreement required")
	})
	huma.Get(api, "/x", func(context.Context, *struct{}) (*struct{}, error) {
		t.Error("handler must not be called")
		return nil, nil
	})

	resp := api.Get("/x")

	if resp.Code != http.StatusForbidden {
		t.Errorf("status = %d, want %d", resp.Code, http.StatusForbidden)
	}
	body := decodeProblem(t, resp)
	if body["code"] != "guidelines_required" {
		t.Errorf("body.code = %v, want guidelines_required", body["code"])
	}
}

// TestWriteHumaErr は、Huma のミドルウェアの中から、作り済みのエラーを、そのステータスと code で書けることを確かめる。
func TestWriteHumaErr(t *testing.T) {
	_, api := humatest.New(t, huma.DefaultConfig("test", "1.0.0"))
	api.UseMiddleware(func(ctx huma.Context, _ func(huma.Context)) {
		WriteHumaErr(api, ctx, huma.Error401Unauthorized("missing or invalid access token"))
	})
	huma.Get(api, "/x", func(context.Context, *struct{}) (*struct{}, error) {
		t.Error("handler must not be called")
		return nil, nil
	})

	resp := api.Get("/x")

	if resp.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want %d", resp.Code, http.StatusUnauthorized)
	}
	if ct := resp.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Errorf("Content-Type = %q, want application/problem+json", ct)
	}
	if body := decodeProblem(t, resp); body["code"] != "unauthorized" {
		t.Errorf("body.code = %v, want unauthorized", body["code"])
	}
}

// TestWriteHumaErr_SameAsWriteErr は、WriteHumaErr の応答が、huma.WriteErr で同じエラーを書いたときと
// 同じ（Content-Type と本文）であることを確かめる。認証のミドルウェアは両方を使うので、応答の形を揃えるため。
// Accept に合わせて形式を選ぶことも確かめる（独自の形式を足した設定で、その形式を求める）。
func TestWriteHumaErr_SameAsWriteErr(t *testing.T) {
	const custom = "application/x-test"
	tests := []struct {
		name   string
		accept string
		wantCT string
	}{
		{"Accept なし", "", "application/problem+json"},
		{"JSON", "application/json", "application/problem+json"},
		{"ほかの形式", custom, custom},
		{"選べない形式（406）", "text/x-unknown", "application/problem+json"},
	}
	serve := func(t *testing.T, accept string, write func(huma.API, huma.Context)) *httptest.ResponseRecorder {
		t.Helper()
		config := huma.DefaultConfig("test", "1.0.0")
		config.Formats = map[string]huma.Format{
			"application/json": huma.DefaultJSONFormat,
			"json":             huma.DefaultJSONFormat, // application/problem+json などの接尾辞で使う
			custom:             huma.DefaultJSONFormat,
		}
		_, api := humatest.New(t, config)
		api.UseMiddleware(func(ctx huma.Context, _ func(huma.Context)) { write(api, ctx) })
		huma.Get(api, "/x", func(context.Context, *struct{}) (*struct{}, error) {
			t.Error("handler must not be called")
			return nil, nil
		})
		var headers []any
		if accept != "" {
			headers = append(headers, "Accept: "+accept)
		}
		return api.Get("/x", headers...)
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := serve(t, tt.accept, func(api huma.API, ctx huma.Context) {
				WriteHumaErr(api, ctx, huma.Error401Unauthorized("missing or invalid access token"))
			})
			want := serve(t, tt.accept, func(api huma.API, ctx huma.Context) {
				_ = huma.WriteErr(api, ctx, http.StatusUnauthorized, "missing or invalid access token")
			})

			if got.Code != want.Code {
				t.Errorf("status = %d, want %d", got.Code, want.Code)
			}
			if ct := got.Header().Get("Content-Type"); ct != tt.wantCT || ct != want.Header().Get("Content-Type") {
				t.Errorf("Content-Type = %q, want %q (huma.WriteErr: %q)", ct, tt.wantCT, want.Header().Get("Content-Type"))
			}
			if got.Body.String() != want.Body.String() {
				t.Errorf("body = %s, want %s", got.Body.String(), want.Body.String())
			}
		})
	}
}
