package problem

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

// logger は、利用者には返さない 5xx の原因を出すロガー。SetLogger で差し替える。
var logger = slog.New(slog.DiscardHandler)

// SetLogger は、5xx の原因をログに出すロガーを設定する。
// 5xx の原因は型名だけを出す。例外の文言には、座標などの値が入りうるため（docs/logging-and-errors.md §3.1）。
func SetLogger(l *slog.Logger) {
	logger = l
}

// ApiError は、RFC 9457 の形式に画面表示用の code を足したエラー。
// Huma.ErrorModel の errors は入力値などを含みうるため、埋め込まずに定義する。
// Huma の検証エラーなどは huma.NewError を通るので、init でこの型を使う。
type ApiError struct {
	Type     string `json:"type,omitempty" format:"uri" default:"about:blank" doc:"A URI reference to human-readable documentation for the problem type."`
	Title    string `json:"title,omitempty" doc:"A short, human-readable summary of the problem type."`
	Status   int    `json:"status,omitempty" doc:"HTTP status code"`
	Detail   string `json:"detail,omitempty" doc:"A fixed developer-facing explanation specific to this problem occurrence."`
	Instance string `json:"instance,omitempty" format:"uri" doc:"A URI reference identifying this problem occurrence."`
	Code     Code   `json:"code,omitempty" doc:"画面の表示を決めるエラーコード"`
}

// Error は error インターフェースを満たす。
func (e *ApiError) Error() string { return e.Detail }

// GetStatus は Huma に HTTP ステータスを伝える。
func (e *ApiError) GetStatus() int { return e.Status }

// ContentType は RFC 9457 のメディアタイプを使う。
func (e *ApiError) ContentType(ct string) string {
	if ct == "application/json" {
		return "application/problem+json"
	}
	if ct == "application/cbor" {
		return "application/problem+cbor"
	}
	return ct
}

// defaultCodes は、コードを指定せずに作られたエラーに付けるコード。
// 422 は位置の失敗と入力の検証の両方に使われるので、対応を付けない。
// 405 など、ここに無いステータスは code を付けない（Huma の既定のまま）。
var defaultCodes = map[int]Code{
	http.StatusBadRequest:          InvalidRequest,
	http.StatusUnauthorized:        Unauthorized,
	http.StatusForbidden:           Forbidden,
	http.StatusNotFound:            NotFound,
	http.StatusTooManyRequests:     RateLimited,
	http.StatusInternalServerError: InternalError,
}

func init() {
	huma.NewError = func(status int, msg string, errs ...error) huma.StatusError {
		return newError(status, defaultCodes[status], msg, errs...)
	}
	// WriteHumaErr が渡した作り済みのエラーは、作り直さずに返す。それ以外は huma.NewError に任せる（Huma の既定と同じ）。
	huma.NewErrorWithContext = func(_ huma.Context, status int, msg string, errs ...error) huma.StatusError {
		if len(errs) == 1 {
			if p, ok := errs[0].(prebuilt); ok {
				return p.err
			}
		}
		return huma.NewError(status, msg, errs...)
	}
}

// New は、コードに対応するステータスの、code 付きのエラーを返す。
// 位置の失敗などは、ステータスが同じでもコードで区別するので、この関数で作る。
func New(code Code, msg string, errs ...error) huma.StatusError {
	return newError(code.Status(), code, msg, errs...)
}

// Write は、Huma のルートの外（panic、どのルートにも当たらないリクエスト）で起きたエラーを、
// code 付きの RFC 9457 の形式（application/problem+json）で w に書く。
func Write(w http.ResponseWriter, code Code, msg string) {
	body := newError(code.Status(), code, msg)
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(body.Status)
	_ = json.NewEncoder(w).Encode(body)
}

// WriteHuma は、Huma のミドルウェアの中で、コードに対応するステータスの code 付きのエラーを ctx に書く。
// huma.WriteErr はステータスから code を決めるので、同じステータスで code を区別するとき
// （403 の guidelines_required と forbidden など）はこちらを使う。
func WriteHuma(api huma.API, ctx huma.Context, code Code, msg string) {
	WriteHumaErr(api, ctx, newError(code.Status(), code, msg))
}

// WriteHumaErr は、Huma のミドルウェアの中で、作り済みのエラー（huma.Error401Unauthorized などで作ったもの）を ctx に書く。
// ハンドラーと同じエラーを返す関数（auth.ProfileError など）を、ミドルウェアでも使うときに使う。
// 書くのは huma.WriteErr に任せる（形式の選び方、406、Transform、クライアントが切断したときの 499 などを Huma と揃える）。
// huma.WriteErr はエラーを作り直すので、作り済みのエラーを prebuilt で包んで渡し、
// 差し替えた huma.NewErrorWithContext（init）で、そのまま取り出す。
func WriteHumaErr(api huma.API, ctx huma.Context, err huma.StatusError) {
	_ = huma.WriteErr(api, ctx, err.GetStatus(), "", prebuilt{err})
}

// prebuilt は、WriteHumaErr が huma.WriteErr に渡す、作り済みのエラー。
// このパッケージの外では作れないので、Huma が NewErrorWithContext に渡す、ほかのエラーと取り違えない。
type prebuilt struct{ err huma.StatusError }

func (p prebuilt) Error() string { return p.err.Error() }

// newError は Huma のエラー生成関数の差し替え先として、RFC 9457 形式のエラーを作る。
// errs はどのステータスでもレスポンスに含めず、5xx のときだけ型名をログに出す（#91、#112）。
func newError(status int, code Code, msg string, errs ...error) *ApiError {
	if status >= http.StatusInternalServerError {
		for _, err := range errs {
			if err != nil {
				logger.Error("error response", slog.Int("status", status), slog.String("error_type", fmt.Sprintf("%T", err)))
			}
		}
	}
	return &ApiError{
		Status: status,
		Title:  http.StatusText(status),
		Detail: msg,
		Code:   code,
	}
}
