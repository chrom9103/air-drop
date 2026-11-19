// Package jsonbody は、リクエストボディを Huma の検証に任せず、ハンドラーで読むエンドポイントの登録を持つ。
// Huma の検証は、型の違う値や壊れた JSON を code のない 422 にするので、400 invalid_request
// （docs/api/README.md §5）にしたいエンドポイントは、ボディを RawBody で受けて自分で読む。
package jsonbody

import (
	"context"
	"reflect"

	"github.com/danielgtaylor/huma/v2"
)

// Register は、ボディを RawBody で受けて自分で読むエンドポイントを登録し、
// OpenAPI には JSON（B のスキーマ）のリクエストボディを載せる。
// RawBody で受けると、Huma はリクエストボディを application/octet-stream として載せる。
// そのため、自分で作ったリクエストボディを渡し、登録した後で Huma が足した octet-stream を消す。
func Register[B, I, O any](api huma.API, op huma.Operation, handler func(context.Context, *I) (*O, error)) {
	body := &huma.RequestBody{
		Required: true,
		Content: map[string]*huma.MediaType{
			"application/json": {Schema: api.OpenAPI().Components.Schemas.Schema(reflect.TypeFor[B](), true, "")},
		},
	}
	op.RequestBody = body
	op.SkipValidateBody = true
	huma.Register(api, op, handler)
	delete(body.Content, "application/octet-stream")
}
