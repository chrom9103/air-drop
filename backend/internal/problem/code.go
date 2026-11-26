// Package problem は、API のエラーを RFC 9457 の形式で返すための型と、エラーコードを持つ。
// エラーコードと HTTP ステータスの対応は docs/api/README.md §5 に従う。
package problem

import "net/http"

// Code は、画面の表示を決めるためにエラーレスポンスの code に入れる値。
type Code string

// エラーコード。docs/api/README.md §5 の表と同じ並びにする。
const (
	InvalidRequest     Code = "invalid_request"
	Unauthorized       Code = "unauthorized"
	GuidelinesRequired Code = "guidelines_required"
	NicknameRequired   Code = "nickname_required"
	Suspended          Code = "suspended"
	Forbidden          Code = "forbidden"
	NotFound           Code = "not_found"
	TankNotFull        Code = "tank_not_full"
	AlreadyReported    Code = "already_reported"
	AlreadyResolved    Code = "already_resolved"
	LowAccuracy        Code = "low_accuracy"
	OutOfCampus        Code = "out_of_campus"
	OutOfRange         Code = "out_of_range"
	PositionRejected   Code = "position_rejected"
	RateLimited        Code = "rate_limited"
	InternalError      Code = "internal_error"
)

// statuses は、各コードの HTTP ステータス。
var statuses = map[Code]int{
	InvalidRequest:     http.StatusBadRequest,
	Unauthorized:       http.StatusUnauthorized,
	GuidelinesRequired: http.StatusForbidden,
	NicknameRequired:   http.StatusForbidden,
	Suspended:          http.StatusForbidden,
	Forbidden:          http.StatusForbidden,
	NotFound:           http.StatusNotFound,
	TankNotFull:        http.StatusConflict,
	AlreadyReported:    http.StatusConflict,
	AlreadyResolved:    http.StatusConflict,
	LowAccuracy:        http.StatusUnprocessableEntity,
	OutOfCampus:        http.StatusUnprocessableEntity,
	OutOfRange:         http.StatusUnprocessableEntity,
	PositionRejected:   http.StatusUnprocessableEntity,
	RateLimited:        http.StatusTooManyRequests,
	InternalError:      http.StatusInternalServerError,
}

// Status は、コードに対応する HTTP ステータスを返す。未知のコードは 500 になる。
func (c Code) Status() int {
	if s, ok := statuses[c]; ok {
		return s
	}
	return http.StatusInternalServerError
}
