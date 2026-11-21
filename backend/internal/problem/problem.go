package problem

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/danielgtaylor/huma/v2"
)

// logger は、利用者には返さない 5xx の原因を出すロガー。SetLogger で差し替える。
var logger = slog.New(slog.DiscardHandler)

// SetLogger は、5xx の原因をログに出すロガーを設定する。
// ログを出すのは、エラーを作るときではなく、レスポンスに書き出すとき（Transform）。
// 5xx の原因は型名（と PostgreSQL の SQLSTATE）だけを出す。例外の文言には、座標などの値が入りうるため（docs/logging-and-errors.md §3.1）。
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

	// causes は、エラーの原因。レスポンスには含めず、5xx を書き出すときに型名だけをログに出す（Transform）。
	causes []error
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
// 405 など、ここに無いステータスは code を付けない（Huma の既定のまま）。
var defaultCodes = map[int]Code{
	http.StatusBadRequest:          InvalidRequest,
	http.StatusUnauthorized:        Unauthorized,
	http.StatusForbidden:           Forbidden,
	http.StatusNotFound:            NotFound,
	http.StatusTooManyRequests:     RateLimited,
	http.StatusInternalServerError: InternalError,
}

// requestErrorStatuses は、Huma がリクエストを読めない・検証に通らないときに使うステータス。
// 422（パラメーターとボディの検証）、413（ボディが大きすぎる）、415（読めない Content-Type）。
// このAPIでは、入力の不正はすべて 400 invalid_request にし、422 は位置の失敗だけに使う（docs/api/README.md §5）。
// そのため、huma.NewError に来たこれらのステータスは 400 にする。
// 位置の失敗の 422 は New で作り、huma.NewError を通らないので、ここで変わらない。
var requestErrorStatuses = map[int]bool{
	http.StatusRequestEntityTooLarge: true,
	http.StatusUnsupportedMediaType:  true,
	http.StatusUnprocessableEntity:   true,
}

func init() {
	// ボディのキーは大文字小文字を区別して検証する。区別しないと、{"Nickname": ...} のような
	// スキーマにないキーが検証を通り、Go の JSON の読み込み（大文字小文字を区別しない）で値が入ってしまう。
	// 区別すると、そうしたキーは知らないキー（additionalProperties: false）として 400 invalid_request になる。
	huma.ValidateStrictCasing = true
	huma.NewError = func(status int, msg string, errs ...error) huma.StatusError {
		// WriteHuma が code を指定したエラーは、その code とステータスで作る
		for _, err := range errs {
			if c, ok := err.(codeError); ok {
				return newError(c.code.Status(), c.code, msg)
			}
		}
		if requestErrorStatuses[status] {
			status = http.StatusBadRequest
		}
		return newError(status, defaultCodes[status], msg, errs...)
	}
}

// DocumentRequestErrors は、huma.OpenAPI の OnAddOperation に付け、OpenAPI のエラーのレスポンスを、
// huma.NewError で変えたステータスに合わせる。
// Huma は、op.Errors があり、パラメーターかボディを持つ操作に、検証のエラーとして 422 を足す。
// その 422 は 400 invalid_request で返るので、responses の 422 を 400 に付け替える。
// 呼ぶ側が op.Errors に自分で 422 を入れた操作（位置の失敗を返すもの）は、422 も残す。
func DocumentRequestErrors(_ *huma.OpenAPI, op *huma.Operation) {
	unprocessable := strconv.Itoa(http.StatusUnprocessableEntity)
	resp, ok := op.Responses[unprocessable]
	if !ok {
		return
	}
	hasInput := len(op.Parameters) > 0 || op.RequestBody != nil
	declared := countStatus(op.Errors, http.StatusUnprocessableEntity)
	if hasInput {
		// Huma が足した分を除く
		declared--
	}
	if declared <= 0 {
		delete(op.Responses, unprocessable)
	}
	badRequest := strconv.Itoa(http.StatusBadRequest)
	if _, ok := op.Responses[badRequest]; !ok && hasInput {
		op.Responses[badRequest] = &huma.Response{
			Description: http.StatusText(http.StatusBadRequest),
			Content:     resp.Content,
		}
	}
}

func countStatus(statuses []int, status int) int {
	n := 0
	for _, s := range statuses {
		if s == status {
			n++
		}
	}
	return n
}

// OrInternal は、err をハンドラーがそのまま返せるエラーにする。
// err がすでにレスポンスのエラー（huma.StatusError。New や location.Verify が返す 404・422 など）ならそのまま返し、
// それ以外（DB・Storage の失敗など）は、原因に err を付けた 500 internal_error にする。
// 500 の原因は、書き出すときに型名だけが記録され、クライアントの切断なら 499 になる（write.go）。
func OrInternal(err error) error {
	if err == nil {
		return nil
	}
	var se huma.StatusError
	if errors.As(err, &se) {
		return err
	}
	return newError(http.StatusInternalServerError, InternalError, "internal server error", err)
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

// WriteHuma は、Huma のミドルウェアの中で、code のエラーを ctx に書く。
// huma.WriteErr はステータスから code を決めるので、同じステータスで code を区別するとき
// （403 の guidelines_required と forbidden など）はこちらを使う。
// 書き出し（形式の選び方など）は huma.WriteErr に任せ、code は codeError で huma.NewError に伝える。
func WriteHuma(api huma.API, ctx huma.Context, code Code, msg string) {
	_ = huma.WriteErr(api, ctx, code.Status(), msg, codeError{code})
}

// codeError は、WriteHuma が huma.WriteErr に渡し、huma.NewError に code を伝える。
// このパッケージの外では作れないので、Huma が渡すほかのエラーと取り違えない。
type codeError struct{ code Code }

func (e codeError) Error() string { return string(e.code) }

// newError は Huma のエラー生成関数の差し替え先として、RFC 9457 形式のエラーを作る。
// errs はどのステータスでもレスポンスに含めず、原因として持つだけにする。
// ログは、作った時点ではなく、書き出すとき（Transform）に1回だけ出す（#154）。
// 作っただけで書き出さないエラーや、作り直したエラーで、ログが重ならないようにするため。
func newError(status int, code Code, msg string, errs ...error) *ApiError {
	var causes []error
	for _, err := range errs {
		if err != nil {
			causes = append(causes, err)
		}
	}
	return &ApiError{
		Status: status,
		Title:  http.StatusText(status),
		Detail: msg,
		Code:   code,
		causes: causes,
	}
}
