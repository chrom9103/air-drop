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

// Error は、RFC 9457 の形式（huma.ErrorModel）に code を足したエラー。
// Huma の検証エラーなどは huma.NewError を通るので、init で同じ型に置き換える。
type Error struct {
	huma.ErrorModel
	Code Code `json:"code,omitempty" doc:"画面の表示を決めるエラーコード"`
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

// newError は huma.NewError と同じ形でエラーを作り、コードを入れる。
// 5xx では errs の文言を返さず、型名だけをログに出す（#91）。
// Huma は、ハンドラーが普通のエラーを返したときも 500 の errs に入れるため、ここで止める。
func newError(status int, code Code, msg string, errs ...error) *Error {
	if status >= http.StatusInternalServerError {
		for _, err := range errs {
			if err != nil {
				logger.Error("error response", slog.Int("status", status), slog.String("error_type", fmt.Sprintf("%T", err)))
			}
		}
		errs = nil
	}
	details := make([]*huma.ErrorDetail, 0, len(errs))
	for _, err := range errs {
		if err == nil {
			continue
		}
		if d, ok := err.(huma.ErrorDetailer); ok {
			details = append(details, d.ErrorDetail())
		} else {
			details = append(details, &huma.ErrorDetail{Message: err.Error()})
		}
	}
	return &Error{
		ErrorModel: huma.ErrorModel{
			Status: status,
			Title:  http.StatusText(status),
			Detail: msg,
			Errors: details,
		},
		Code: code,
	}
}
