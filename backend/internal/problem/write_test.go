package problem

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"
)

// errorResponseLog は、5xx の原因のログの msg。
const errorResponseLog = `"msg":"error response"`

// captureLogs は、このパッケージのロガーの出力を、テストの間だけ取り出す。
func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	SetLogger(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { SetLogger(slog.New(slog.DiscardHandler)) })
	return &buf
}

// get は、ctx で GET path を送る。
func get(ctx context.Context, api humatest.TestAPI, path string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil)
	rec := httptest.NewRecorder()
	api.Adapter().ServeHTTP(rec, req)
	return rec
}

// registerOK は、成功（本文がないので 204）を返す /ok を登録する。
func registerOK(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "get-ok",
		Method:      http.MethodGet,
		Path:        "/ok",
	}, func(context.Context, *struct{}) (*struct{}, error) { return &struct{}{}, nil })
}

// writeErrorFrom は、5xx のエラーを書く経路。ハンドラーが返すものと、ミドルウェアが huma.WriteErr で書くものがある。
var writeErrorFrom = []struct {
	name string
	// newAPI は、cause の 500 を書く /fail を持つ API を作る。/fail は、書く前に beforeWrite を呼ぶ。
	newAPI func(t *testing.T, beforeWrite func(), cause error) humatest.TestAPI
}{
	{"ハンドラー", func(t *testing.T, beforeWrite func(), cause error) humatest.TestAPI {
		api := newTestAPI(t)
		huma.Register(api, huma.Operation{
			OperationID: "fail",
			Method:      http.MethodGet,
			Path:        "/fail",
		}, func(context.Context, *struct{}) (*struct{}, error) {
			beforeWrite()
			return nil, huma.Error500InternalServerError("internal server error", cause)
		})
		return api
	}},
	{"ミドルウェア", func(t *testing.T, beforeWrite func(), cause error) humatest.TestAPI {
		api := newTestAPI(t)
		api.UseMiddleware(func(ctx huma.Context, next func(huma.Context)) {
			if ctx.Operation().Path != "/fail" {
				next(ctx)
				return
			}
			beforeWrite()
			_ = huma.WriteErr(api, ctx, http.StatusInternalServerError, "internal server error", cause)
		})
		huma.Register(api, huma.Operation{
			OperationID: "fail",
			Method:      http.MethodGet,
			Path:        "/fail",
		}, func(context.Context, *struct{}) (*struct{}, error) {
			t.Error("handler must not be called")
			return nil, nil
		})
		return api
	}},
}

// TestTransform_ClientClosed は、5xx を書き出すときに、クライアントの切断だけを 499 にし、
// 原因のログを出さないことを確かめる（#154）。切断とするのは、リクエストの context が Canceled で、
// かつ原因が context.Canceled を包んでいるときだけ。どちらかが欠ければ 500 のまま記録する。
func TestTransform_ClientClosed(t *testing.T) {
	tests := []struct {
		name       string
		cancel     bool // 書く前に、リクエストの context を取り消す（クライアントの切断）
		cause      error
		wantStatus int
	}{
		{"切断", true, context.Canceled, StatusClientClosedRequest},
		{"包んだ切断", true, fmt.Errorf("query: %w", context.Canceled), StatusClientClosedRequest},
		{"切断と DB のエラーが重なった", true, errors.New("too many connections"), http.StatusInternalServerError},
		{"切断と期限切れが重なった", true, context.DeadlineExceeded, http.StatusInternalServerError},
		{"サーバーの内部の取り消し", false, context.Canceled, http.StatusInternalServerError},
	}
	for _, from := range writeErrorFrom {
		for _, tt := range tests {
			t.Run(from.name+"/"+tt.name, func(t *testing.T) {
				logs := captureLogs(t)
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				beforeWrite := func() {}
				if tt.cancel {
					beforeWrite = cancel
				}
				api := from.newAPI(t, beforeWrite, tt.cause)

				rec := get(ctx, api, "/fail")

				if rec.Code != tt.wantStatus {
					t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
				}
				wantLogs := 0
				if tt.wantStatus >= http.StatusInternalServerError {
					wantLogs = 1
				}
				if got := strings.Count(logs.String(), errorResponseLog); got != wantLogs {
					t.Errorf("error response logs = %d, want %d: %s", got, wantLogs, logs.String())
				}
				if tt.wantStatus == StatusClientClosedRequest {
					if body := decodeProblem(t, rec); body["code"] != nil {
						t.Errorf("body.code = %v, want none", body["code"])
					}
				}
			})
		}
	}
}

// TestTransform_WithoutMiddleware は、Middleware を付けていなければ、切断でも 500 のまま記録することを確かめる。
// ステータスを差し替えられないのに 499 の本文を書くと、ステータスと本文が食い違うため。
func TestTransform_WithoutMiddleware(t *testing.T) {
	logs := captureLogs(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	config := huma.DefaultConfig("test", "1.0.0")
	Configure(&config)
	_, api := humatest.New(t, config)
	huma.Register(api, huma.Operation{
		OperationID: "fail",
		Method:      http.MethodGet,
		Path:        "/fail",
	}, func(context.Context, *struct{}) (*struct{}, error) {
		cancel()
		return nil, huma.Error500InternalServerError("internal server error", context.Canceled)
	})

	rec := get(ctx, api, "/fail")

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	if body := decodeProblem(t, rec); body["status"] != float64(http.StatusInternalServerError) {
		t.Errorf("body.status = %v, want %d", body["status"], http.StatusInternalServerError)
	}
	if got := strings.Count(logs.String(), errorResponseLog); got != 1 {
		t.Errorf("error response logs = %d, want 1: %s", got, logs.String())
	}
}

// TestTransform_LogsOnce は、5xx の原因のログを、書き出したときに1回だけ出すことを確かめる（#154）。
// auth.Authorize のように、作ったエラーのステータスと文言で huma.WriteErr を呼び直しても、2回出ない。
// 作っただけで書き出さないエラーは、ログを出さない。
func TestTransform_LogsOnce(t *testing.T) {
	logs := captureLogs(t)
	api := newTestAPI(t)
	cause := errors.New("db is down")
	api.UseMiddleware(func(ctx huma.Context, next func(huma.Context)) {
		// 作っただけのエラー
		_ = huma.Error500InternalServerError("internal server error", cause)
		if ctx.Operation().Path != "/fail" {
			next(ctx)
			return
		}
		se := huma.Error500InternalServerError("internal server error", cause)
		_ = huma.WriteErr(api, ctx, se.GetStatus(), se.Error(), cause)
	})
	registerOK(api)
	huma.Register(api, huma.Operation{
		OperationID: "fail",
		Method:      http.MethodGet,
		Path:        "/fail",
	}, func(context.Context, *struct{}) (*struct{}, error) { return &struct{}{}, nil })

	if rec := api.Get("/ok"); rec.Code != http.StatusNoContent {
		t.Fatalf("/ok status = %d, want %d", rec.Code, http.StatusNoContent)
	}
	if got := strings.Count(logs.String(), errorResponseLog); got != 0 {
		t.Errorf("error response logs for /ok = %d, want 0: %s", got, logs.String())
	}

	if rec := api.Get("/fail"); rec.Code != http.StatusInternalServerError {
		t.Fatalf("/fail status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	if got := strings.Count(logs.String(), errorResponseLog); got != 1 {
		t.Errorf("error response logs for /fail = %d, want 1: %s", got, logs.String())
	}
}
