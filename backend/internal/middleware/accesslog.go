// Package middleware は、ルーター全体に付ける HTTP のミドルウェアを用意する。
// どのミドルウェアを付けるかは internal/server が決める。
package middleware

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
)

// AccessLog は、リクエストごとにメソッド、ルートのパターン、ステータス、所要時間を出す chi のミドルウェアを返す。
// リクエストのボディ、クエリ文字列、ヘッダー（Authorization を含む）、実際のパスは出さない。
// パスは実際の値（Drop ID などを含む）ではなく、/v1/drops/{id} のようなパターンで出す。
// どのルートにも当たらなかったときは、パターンを空にする。
func AccessLog(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := chimiddleware.NewWrapResponseWriter(w, r.ProtoMajor)

			next.ServeHTTP(ww, r)

			status := ww.Status()
			if status == 0 {
				status = http.StatusOK
			}
			logger.LogAttrs(r.Context(), levelForStatus(status), "request",
				slog.String("method", r.Method),
				slog.String("route", chi.RouteContext(r.Context()).RoutePattern()),
				slog.Int("status", status),
				slog.Int64("duration_ms", time.Since(start).Milliseconds()),
			)
		})
	}
}

func levelForStatus(status int) slog.Level {
	switch {
	case status >= 500:
		return slog.LevelError
	case status >= 400:
		return slog.LevelWarn
	default:
		return slog.LevelInfo
	}
}
