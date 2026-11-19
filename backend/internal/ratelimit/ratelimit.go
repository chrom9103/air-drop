// Package ratelimit は、利用者ごとにリクエスト数の上限をかける Huma のミドルウェアを持つ。
// スクリプトによる大量のリクエストから API と無料枠を守るため（docs/api/README.md §3.3）。
package ratelimit

import (
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/httprate"

	"github.com/chrom9103/air-drop/backend/internal/auth"
)

// window は、上限を数える時間の幅。
const window = time.Minute

// Middleware は、認証済みの利用者ごとに、1分あたり perMinute 回までリクエストを受け付ける。
// 超えたら 429（code: rate_limited）を返し、Retry-After などのヘッダーを付ける。
// 利用者 ID が要るので、auth.Authenticate より後に付ける（auth.Authorize より前。server.New）。認証のない操作は数えない。
// カウンターはインスタンスのメモリにあるので、Cloud Run のインスタンスごとに数える。
// キーの利用者 ID はログに出さない。
func Middleware(api huma.API, perMinute int) func(huma.Context, func(huma.Context)) {
	limiter := httprate.NewRateLimiter(perMinute, window)
	return func(ctx huma.Context, next func(huma.Context)) {
		userID, ok := auth.UserID(ctx.Context())
		if !ok {
			next(ctx)
			return
		}
		// OnLimit はヘッダーを ResponseWriter に、上限の上書きなどを Request の context から読む。
		// アダプター（chi など）に依らないよう、ヘッダーだけを受け取る入れ物を渡し、あとで ctx に写す。
		// メモリのカウンターはエラーを返さないので、true は上限を超えたときだけになる。
		w := headerRecorder{http.Header{}}
		r := (&http.Request{}).WithContext(ctx.Context())
		limited := limiter.OnLimit(w, r, userID.String())
		for name, values := range w.header {
			for _, v := range values {
				ctx.AppendHeader(name, v)
			}
		}
		if limited {
			_ = huma.WriteErr(api, ctx, http.StatusTooManyRequests, "rate limit exceeded")
			return
		}
		next(ctx)
	}
}

// headerRecorder は、ヘッダーだけを受け取る http.ResponseWriter。本文とステータスは捨てる。
type headerRecorder struct {
	header http.Header
}

func (h headerRecorder) Header() http.Header         { return h.header }
func (h headerRecorder) Write(b []byte) (int, error) { return len(b), nil }
func (h headerRecorder) WriteHeader(int)             {}
