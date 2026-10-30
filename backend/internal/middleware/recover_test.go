package middleware_test

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/chrom9103/air-drop/backend/internal/logging"
	"github.com/chrom9103/air-drop/backend/internal/middleware"
)

// panicValue は、ログに出てはいけない panic の値。架空の値を使う。
const panicValue = "test-panic-value lat=35.5"

func writeTeapot(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusTeapot)
}

func TestRecover_LogsTypeAndStackOnly(t *testing.T) {
	var buf bytes.Buffer
	h := middleware.Recover(logging.New(&buf, slog.LevelDebug), writeTeapot)(
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic(panicValue) }),
	)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

	if rec.Code != http.StatusTeapot {
		t.Errorf("status = %d, want %d (onPanic のレスポンス)", rec.Code, http.StatusTeapot)
	}
	if strings.Contains(buf.String(), panicValue) {
		t.Errorf("log contains the panic value: %s", buf.String())
	}
	lines := decodeLines(t, &buf)
	if len(lines) != 1 {
		t.Fatalf("got %d log lines, want 1: %s", len(lines), buf.String())
	}
	got := lines[0]
	if got["severity"] != "ERROR" || got["message"] != "panic" {
		t.Errorf("severity, message = %v, %v, want ERROR, panic", got["severity"], got["message"])
	}
	if got["panic_type"] != "string" {
		t.Errorf("panic_type = %v, want string", got["panic_type"])
	}
	stack, _ := got["stack"].([]any)
	if len(stack) == 0 || !strings.Contains(stack[0].(string), "recover_test.go") {
		t.Errorf("stack should start at the panicking function: %v", got["stack"])
	}
}

// TestRecover_AbortsAfterHeaderWritten は、レスポンスを書き始めたあとの panic では onPanic を呼ばず、
// 接続を切らせることを確かめる。ログは出す。
func TestRecover_AbortsAfterHeaderWritten(t *testing.T) {
	var buf bytes.Buffer
	h := middleware.Recover(logging.New(&buf, slog.LevelDebug), writeTeapot)(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
			panic(panicValue)
		}),
	)

	rec := httptest.NewRecorder()
	if got := recoverServe(h, rec); got != http.ErrAbortHandler {
		t.Fatalf("recovered = %v, want http.ErrAbortHandler", got)
	}
	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d (onPanic は呼ばない)", rec.Code, http.StatusOK)
	}
	if lines := decodeLines(t, &buf); len(lines) != 1 || lines[0]["message"] != "panic" {
		t.Errorf("want one panic log line: %s", buf.String())
	}
}

// TestRecover_PassesAbortHandler は、http.ErrAbortHandler を受け止めず、ログも出さないことを確かめる。
func TestRecover_PassesAbortHandler(t *testing.T) {
	var buf bytes.Buffer
	h := middleware.Recover(logging.New(&buf, slog.LevelDebug), writeTeapot)(
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }),
	)

	if got := recoverServe(h, httptest.NewRecorder()); got != http.ErrAbortHandler {
		t.Fatalf("recovered = %v, want http.ErrAbortHandler", got)
	}
	if buf.Len() != 0 {
		t.Errorf("want no log, got %s", buf.String())
	}
}

// TestRecover_InsideAccessLog は、アクセスログの内側に付けたとき、panic したリクエストが 500 として記録されることを確かめる。
func TestRecover_InsideAccessLog(t *testing.T) {
	var buf bytes.Buffer
	logger := logging.New(&buf, slog.LevelDebug)
	router := chi.NewRouter()
	router.Use(middleware.AccessLog(logger))
	router.Use(middleware.Recover(logger, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	router.Get("/panic", func(http.ResponseWriter, *http.Request) { panic(errors.New(panicValue)) })

	router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/panic", nil))

	lines := decodeLines(t, &buf)
	if len(lines) != 2 {
		t.Fatalf("got %d log lines, want 2 (panic, request): %s", len(lines), buf.String())
	}
	access := lines[1]
	if access["message"] != "request" || access["route"] != "/panic" || access["status"] != float64(http.StatusInternalServerError) {
		t.Errorf("access log = %v, want request /panic 500", access)
	}
}

// recoverServe は、h が panic させた値を返す。panic しなければ nil を返す。
func recoverServe(h http.Handler, w http.ResponseWriter) (recovered any) {
	defer func() { recovered = recover() }()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
	return nil
}
