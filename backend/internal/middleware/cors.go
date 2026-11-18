package middleware

import (
	"net/http"

	"github.com/go-chi/cors"
)

// corsMaxAgeSeconds は、ブラウザがプリフライトの結果をキャッシュする秒数。
// 主なブラウザの上限（Chrome は 2 時間）より短くする。
const corsMaxAgeSeconds = 600

// CORS は、allowedOrigins のオリジンからのブラウザの呼び出しだけを許す chi のミドルウェアを返す。
// オリジンは完全一致で比べ、ワイルドカードは使わない（config でも弾く）。allowedOrigins が空なら、どれも許可しない。
// 認証は Cookie ではなく Authorization ヘッダーで送るので、credentials は許可しない。
// プリフライト（OPTIONS）はここで応答し、後ろのハンドラーには渡さない。
func CORS(allowedOrigins []string) func(http.Handler) http.Handler {
	allowed := make(map[string]struct{}, len(allowedOrigins))
	for _, o := range allowedOrigins {
		allowed[o] = struct{}{}
	}
	return cors.Handler(cors.Options{
		// AllowedOrigins は使わない。go-chi/cors は、空の一覧や "*" を含む一覧を「すべて許可」と扱うため
		AllowOriginFunc: func(_ *http.Request, origin string) bool {
			_, ok := allowed[origin]
			return ok
		},
		AllowedMethods: []string{http.MethodGet, http.MethodPost, http.MethodPatch, http.MethodDelete},
		AllowedHeaders: []string{"Authorization", "Content-Type"},
		// 429 のときに、いつ試し直せるかをフロントから読めるようにする
		ExposedHeaders:   []string{"Retry-After"},
		AllowCredentials: false,
		MaxAge:           corsMaxAgeSeconds,
	})
}
