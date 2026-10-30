package middleware

import (
	"fmt"
	"log/slog"
	"net/http"
	"runtime"

	chimiddleware "github.com/go-chi/chi/v5/middleware"
)

// maxStackFrames は、panic のログに出すスタックの深さの上限。
const maxStackFrames = 32

// Recover は、ハンドラーの panic を受け止めてログに出し、onPanic でレスポンスを書く chi のミドルウェアを返す。
// panic の値や、runtime.Stack が出す関数の引数には個人情報が入りうるので、ログには値の型と、
// 関数名・ファイル・行だけのスタックを出す。
// レスポンスを書き始めたあとの panic では、続きを書けないので接続を切る（http.ErrAbortHandler）。
// http.ErrAbortHandler 自体は、net/http に接続を切らせる合図なので受け止めない。
func Recover(logger *slog.Logger, onPanic http.HandlerFunc) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ww := chimiddleware.NewWrapResponseWriter(w, r.ProtoMajor)
			defer func() {
				rvr := recover()
				if rvr == nil {
					return
				}
				if rvr == http.ErrAbortHandler {
					panic(rvr)
				}
				logger.LogAttrs(r.Context(), slog.LevelError, "panic",
					slog.String("panic_type", fmt.Sprintf("%T", rvr)),
					slog.Any("stack", stackFrames()),
				)
				if ww.Status() != 0 {
					panic(http.ErrAbortHandler)
				}
				onPanic(ww, r)
			}()

			next.ServeHTTP(ww, r)
		})
	}
}

// stackFrames は、panic した地点からのスタックを「関数名 ファイル:行」の形で返す。引数の値は含めない。
func stackFrames() []string {
	pcs := make([]uintptr, maxStackFrames)
	// runtime.Callers、stackFrames、Recover の defer の関数、runtime.gopanic を飛ばす。
	n := runtime.Callers(4, pcs)
	frames := runtime.CallersFrames(pcs[:n])
	var stack []string
	for {
		f, more := frames.Next()
		stack = append(stack, fmt.Sprintf("%s %s:%d", f.Function, f.File, f.Line))
		if !more {
			return stack
		}
	}
}
