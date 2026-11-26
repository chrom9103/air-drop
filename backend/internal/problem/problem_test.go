package problem

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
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
		{AlreadyReported, http.StatusConflict},
		{AlreadyResolved, http.StatusConflict},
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

// newTestAPI は、本番（server.New・apiconfig.Config）と同じく、Configure と Middleware を付けた API を作る。
func newTestAPI(t *testing.T) humatest.TestAPI {
	t.Helper()
	config := huma.DefaultConfig("test", "1.0.0")
	Configure(&config)
	_, api := humatest.New(t, config)
	api.UseMiddleware(Middleware)
	return api
}

// serveErr は、op が err を返すハンドラーを登録し、そのレスポンスを返す。
func serveErr(t *testing.T, err error) *httptest.ResponseRecorder {
	t.Helper()
	api := newTestAPI(t)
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
		Forbidden, NotFound, TankNotFull, AlreadyReported, AlreadyResolved, LowAccuracy, OutOfCampus, OutOfRange,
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
		{"4xx Huma validation", http.StatusBadRequest, "validation failed", func(detail *huma.ErrorDetail) error {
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

// TestHumaNoDefaultCode は、コードを決めないステータス（405 など）には code を付けないことを確かめる。
func TestHumaNoDefaultCode(t *testing.T) {
	body := decodeProblem(t, serveErr(t, huma.Error405MethodNotAllowed("method")))
	if _, ok := body["code"]; ok {
		t.Errorf("body has code %v, want none", body["code"])
	}
}

// TestHumaRequestErrorStatus は、Huma の標準のエラー関数で作った 413・415・422 が、
// 400 invalid_request になることを確かめる（入力の不正は 400。422 は位置の失敗だけに使う）。
func TestHumaRequestErrorStatus(t *testing.T) {
	tests := []struct {
		name string
		err  error
	}{
		{"413", huma.NewError(http.StatusRequestEntityTooLarge, "too large")},
		{"415", huma.Error415UnsupportedMediaType("unsupported")},
		{"422", huma.Error422UnprocessableEntity("validation failed")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := serveErr(t, tt.err)
			if rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
			}
			if body := decodeProblem(t, rec); body["code"] != string(InvalidRequest) {
				t.Errorf("body.code = %v, want %q", body["code"], InvalidRequest)
			}
		})
	}
}

// TestWriteHuma は、ミドルウェアから書いたエラーに、指定した code とそのステータスが入ることを確かめる。
// 同じステータスの別の code（403 の guidelines_required）や、入力の検証と同じステータスの code
// （422 の low_accuracy。400 にしない）も、指定どおりになることを見る。
func TestWriteHuma(t *testing.T) {
	for _, c := range []Code{GuidelinesRequired, Forbidden, LowAccuracy, InternalError} {
		t.Run(string(c), func(t *testing.T) {
			_, api := humatest.New(t, huma.DefaultConfig("test", "1.0.0"))
			api.UseMiddleware(func(ctx huma.Context, _ func(huma.Context)) {
				WriteHuma(api, ctx, c, "developer detail")
			})
			huma.Register(api, huma.Operation{
				OperationID: "get-test",
				Method:      http.MethodGet,
				Path:        "/test",
			}, func(context.Context, *struct{}) (*struct{}, error) {
				t.Error("handler must not be called")
				return nil, nil
			})

			rec := api.Get("/test")

			if rec.Code != c.Status() {
				t.Errorf("status = %d, want %d", rec.Code, c.Status())
			}
			body := decodeProblem(t, rec)
			if body["code"] != string(c) {
				t.Errorf("body.code = %v, want %q", body["code"], c)
			}
			if body["detail"] != "developer detail" {
				t.Errorf("body.detail = %v, want %q", body["detail"], "developer detail")
			}
		})
	}
}

// TestOrInternal は、レスポンスのエラーはそのまま返し、それ以外は原因を付けた 500 にすることを確かめる。
func TestOrInternal(t *testing.T) {
	if OrInternal(nil) != nil {
		t.Error("OrInternal(nil) != nil")
	}

	notFound := New(NotFound, "drop not found")
	if got := OrInternal(notFound); got != notFound {
		t.Errorf("OrInternal(problem error) = %v, want the same error", got)
	}
	wrapped := fmt.Errorf("wrapped: %w", notFound)
	if got := OrInternal(wrapped); got != wrapped {
		t.Errorf("OrInternal(wrapped problem error) = %v, want the same error", got)
	}

	cause := errors.New("connection refused")
	var ae *ApiError
	if !errors.As(OrInternal(cause), &ae) {
		t.Fatalf("OrInternal(plain error) is not *ApiError")
	}
	if ae.Status != http.StatusInternalServerError || ae.Code != InternalError {
		t.Errorf("status, code = %d, %q, want 500, %q", ae.Status, ae.Code, InternalError)
	}
	if !slices.Contains(ae.causes, cause) {
		t.Error("500 のエラーに原因が付いていません")
	}
	if rec := serveErr(t, OrInternal(cause)); rec.Code != http.StatusInternalServerError {
		t.Errorf("response status = %d, want 500", rec.Code)
	}
}
