package problem

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5/pgconn"
)

// StatusClientClosedRequest は、クライアントが切断したリクエストに付けるステータス（Huma と同じ 499）。
// 5xx として記録しないために使う。レスポンスは利用者に届かず、アクセスログに残るだけ。
const StatusClientClosedRequest = 499

// Configure は、Huma の設定に、このパッケージのエラーの扱いを足す。
//   - Transform を Transformers の先頭に足す（Huma が足す $schema のリンクより先に、*ApiError のまま受け取るため）。
//   - DocumentRequestErrors を OnAddOperation に足す。
//
// 切断を 499 にするには、Middleware も付ける。本番（server.New）とハンドラーのテスト（testutil.NewHandlerAPI）は、
// apiconfig.UseMiddleware で付ける。
func Configure(config *huma.Config) {
	config.Transformers = append([]huma.Transformer{Transform}, config.Transformers...)
	config.OpenAPI.OnAddOperation = append(config.OpenAPI.OnAddOperation, DocumentRequestErrors)
}

// writeState は、Transform が決めたステータスを、Middleware が付けた statusContext に伝える。
type writeState struct {
	status int
}

type writeStateKey struct{}

// Middleware は、Transform がクライアントの切断と判定したとき、レスポンスのステータスを 499 にできるようにする
// Huma のミドルウェア。Huma は、本文を Transform してからステータスを書くので、Transform が決めたステータスを
// SetStatus で差し替える。ほかのミドルウェア（認証など）が書くエラーにも効くよう、最初に付ける。
// 付けないと、Transform は切断を判定せず、ふつうの 5xx として扱う（障害を見逃さない側に倒す）。
func Middleware(ctx huma.Context, next func(huma.Context)) {
	state := &writeState{}
	next(&statusContext{humaContext: huma.WithValue(ctx, writeStateKey{}, state), state: state})
}

// humaContext は、statusContext に huma.Context を埋め込むための別名。
// huma.Context をそのまま埋め込むと、フィールド名の Context がメソッドの Context() とぶつかる。
type humaContext = huma.Context

// statusContext は、Transform が決めたステータスで SetStatus を書き換える huma.Context。
type statusContext struct {
	humaContext
	state *writeState
}

// SetStatus は、Transform がステータスを決めていれば、そのステータスを書く。
func (c *statusContext) SetStatus(code int) {
	if c.state.status != 0 {
		code = c.state.status
	}
	c.humaContext.SetStatus(code)
}

// Transform は、Huma がレスポンスを書き出す直前に呼ぶ Transformer（Configure で付ける）。
// ハンドラーが返したエラーも、ミドルウェアが huma.WriteErr で書くエラーも、ここを1回だけ通る。
// 5xx の *ApiError について、次のどちらかを行う。
//   - クライアントが切断していれば、499 にして、原因のログを出さない（clientClosed）。
//   - それ以外は、原因の型名をログに出す（logServerError）。
func Transform(ctx huma.Context, _ string, v any) (any, error) {
	e, ok := v.(*ApiError)
	if !ok || e.Status < http.StatusInternalServerError {
		return v, nil
	}
	if state, ok := ctx.Context().Value(writeStateKey{}).(*writeState); ok && clientClosed(ctx.Context(), e.causes) {
		state.status = StatusClientClosedRequest
		return newError(StatusClientClosedRequest, "", "client closed request"), nil
	}
	logServerError(ctx.Context(), e)
	return v, nil
}

// clientClosed は、5xx の原因が、クライアントの切断かを判定する。
// リクエストの context が Canceled で、かつ原因のどれかが context.Canceled を包んでいるときだけ切断とする。
// context だけで決めると、DB の本当のエラー（接続数の超過など）とクライアントの切断が重なったときに、
// 障害を 499 に埋もれさせてしまう。原因だけで決めると、サーバーの内部で取り消した処理も切断に見える。
// profile.Store などが付ける期限切れ（context.DeadlineExceeded）は切断ではないので、5xx のまま記録する。
func clientClosed(ctx context.Context, causes []error) bool {
	if !errors.Is(ctx.Err(), context.Canceled) {
		return false
	}
	return slices.ContainsFunc(causes, func(err error) bool { return errors.Is(err, context.Canceled) })
}

// logServerError は、5xx の原因を1行のログに出す。原因のないエラーは、アクセスログに任せて出さない。
// 原因の文言は出さず、型名と、PostgreSQL のエラーなら SQLSTATE（権限エラーの 42501、接続数の超過の 53300 など）
// だけを出す。SQLSTATE はエラーの種類を表すコードで、値を含まない（docs/logging-and-errors.md §3.1、#144）。
func logServerError(ctx context.Context, e *ApiError) {
	if len(e.causes) == 0 {
		return
	}
	types := make([]string, 0, len(e.causes))
	for _, err := range e.causes {
		types = append(types, fmt.Sprintf("%T", err))
	}
	attrs := []slog.Attr{
		slog.Int("status", e.Status),
		slog.String("error_type", strings.Join(types, ",")),
	}
	for _, err := range e.causes {
		if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok {
			attrs = append(attrs, slog.String("sqlstate", pgErr.Code))
			break
		}
	}
	logger.LogAttrs(ctx, slog.LevelError, "error response", attrs...)
}
