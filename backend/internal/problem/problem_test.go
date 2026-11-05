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
		})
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
