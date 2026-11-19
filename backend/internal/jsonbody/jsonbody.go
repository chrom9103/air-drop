// Package jsonbody は、リクエストボディを Huma の検証に任せず、ハンドラーで読むエンドポイントの登録を持つ。
// Huma の検証は、型の違う値や壊れた JSON を code のない 422 にするので、400 invalid_request
// （docs/api/README.md §5）にしたいエンドポイントは、ボディを RawBody で受けて自分で読む。
package jsonbody

import (
	"context"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strconv"

	"github.com/danielgtaylor/huma/v2"
)

// Register は、ボディを RawBody で受けて自分で読むエンドポイントを登録し、
// OpenAPI には JSON（B のスキーマ）のリクエストボディを載せる。
// RawBody で受けると、Huma はリクエストボディを application/octet-stream として載せる。
// そのため、自分で作ったリクエストボディを渡し、登録した後で Huma が足した octet-stream を消す。
// また、Huma は op.Errors があるとボディのある操作に 422 を足すが、ボディを検証しないので 422 は返さない。
// 呼ぶ側が op.Errors に 422 を入れていなければ、登録した後で消す。
func Register[B, I, O any](api huma.API, op huma.Operation, handler func(context.Context, *I) (*O, error)) {
	body := &huma.RequestBody{
		Required: true,
		Content: map[string]*huma.MediaType{
			"application/json": {Schema: api.OpenAPI().Components.Schemas.Schema(reflect.TypeFor[B](), true, "")},
		},
	}
	op.RequestBody = body
	op.SkipValidateBody = true
	// Huma は op を値で受け取るので、登録した後に書き換えられるよう、Responses の map を先に作って渡す。
	responses := make(map[string]*huma.Response, len(op.Responses))
	maps.Copy(responses, op.Responses)
	op.Responses = responses
	keep422 := slices.Contains(op.Errors, http.StatusUnprocessableEntity)
	huma.Register(api, op, handler)
	delete(body.Content, "application/octet-stream")
	if !keep422 {
		delete(responses, strconv.Itoa(http.StatusUnprocessableEntity))
	}
}
