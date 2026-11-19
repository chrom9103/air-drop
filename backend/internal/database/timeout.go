package database

import (
	"context"
	"time"
)

// QueryTimeout は、リクエストの処理中に DB の呼び出しを待つ上限。
// DB や pooler が応答しないときに、リクエストとプールの接続が止まったままにならないようにする。
const QueryTimeout = 5 * time.Second

// WithQueryTimeout は、ctx に QueryTimeout の期限を付けて返す。
// 認証のミドルウェアとハンドラーは、DB を呼ぶときにこれを使う。cancel は呼び終えたらすぐに呼ぶ。
func WithQueryTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, QueryTimeout)
}
