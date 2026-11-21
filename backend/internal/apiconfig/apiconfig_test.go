package apiconfig

import (
	"context"
	"net/http"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"

	"github.com/chrom9103/air-drop/backend/internal/auth"
)

// TestConfig_DeclaresBearer は、OpenAPI に Bearer の JWT の認証方式が載ることを確かめる。
// フロントは、この宣言をもとに Authorization ヘッダーを付ける。
func TestConfig_DeclaresBearer(t *testing.T) {
	api := humachi.New(chi.NewRouter(), Config())
	scheme, ok := api.OpenAPI().Components.SecuritySchemes[auth.SchemeName]
	if !ok {
		t.Fatalf("OpenAPI does not declare the %q security scheme", auth.SchemeName)
	}
	if scheme.Type != "http" || scheme.Scheme != "bearer" {
		t.Errorf("security scheme = %s/%s, want http/bearer", scheme.Type, scheme.Scheme)
	}
}

// TestConfig_DocumentsRequestErrorsAs400 は、Config を使うと、入力の検証のエラーが
// OpenAPI に 422 ではなく 400 として載ることを確かめる（problem.DocumentRequestErrors を付けている）。
func TestConfig_DocumentsRequestErrorsAs400(t *testing.T) {
	api := humachi.New(chi.NewRouter(), Config())
	huma.Register(api, huma.Operation{
		OperationID: "post-test",
		Method:      http.MethodPost,
		Path:        "/test",
		Errors:      []int{http.StatusForbidden},
	}, func(context.Context, *struct{ Body struct{ Name string } }) (*struct{}, error) {
		return &struct{}{}, nil
	})
	responses := api.OpenAPI().Paths["/test"].Post.Responses
	if _, ok := responses["422"]; ok {
		t.Error("responses has 422, want none")
	}
	if _, ok := responses["400"]; !ok {
		t.Error("responses has no 400")
	}
}
