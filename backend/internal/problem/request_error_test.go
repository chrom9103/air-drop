package problem

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"
)

// testBody は、検証を確かめるためのリクエストボディ。
type testBody struct {
	Name string `json:"name" minLength:"1" maxLength:"4"`
}

type testInput struct {
	ID   int `path:"id" minimum:"1"`
	Body testBody
}

// newRequestErrorAPI は、本番と同じく DocumentRequestErrors を付けた API に、ボディを持つ操作を登録する。
func newRequestErrorAPI(t *testing.T, op huma.Operation) humatest.TestAPI {
	t.Helper()
	config := huma.DefaultConfig("test", "1.0.0")
	config.OpenAPI.OnAddOperation = append(config.OpenAPI.OnAddOperation, DocumentRequestErrors)
	_, api := humatest.New(t, config)
	huma.Register(api, op, func(context.Context, *testInput) (*struct{}, error) {
		return &struct{}{}, nil
	})
	return api
}

func postOp() huma.Operation {
	return huma.Operation{
		OperationID:  "post-test",
		Method:       http.MethodPost,
		Path:         "/test/{id}",
		MaxBodyBytes: 64,
		Errors:       []int{http.StatusForbidden},
	}
}

// TestRequestErrors_AreInvalidRequest は、Huma がリクエストを読めない・検証に通らないときに、
// どれも 400 invalid_request になり、入力値をレスポンスに含めないことを確かめる（docs/api/README.md §5）。
func TestRequestErrors_AreInvalidRequest(t *testing.T) {
	const secret = "private-731"
	tests := []struct {
		name        string
		path        string
		contentType string
		body        string
	}{
		{"壊れた JSON", "/test/1", "application/json", `{"name":"` + secret},
		{"型が違う", "/test/1", "application/json", `{"name":731}`},
		{"必須のキーがない", "/test/1", "application/json", `{}`},
		{"知らないキーがある", "/test/1", "application/json", `{"name":"a","` + secret + `":1}`},
		{"大文字小文字の違うキー", "/test/1", "application/json", `{"Name":"a"}`},
		{"範囲外の値", "/test/1", "application/json", `{"name":"` + secret + `"}`},
		{"オブジェクトでない", "/test/1", "application/json", `["` + secret + `"]`},
		{"ボディが空", "/test/1", "application/json", ``},
		{"ボディが大きすぎる", "/test/1", "application/json", `{"name":"` + strings.Repeat("a", 100) + `"}`},
		{"読めない Content-Type", "/test/1", "application/xml", `<name>` + secret + `</name>`},
		{"パスのパラメーターが範囲外", "/test/0", "application/json", `{"name":"a"}`},
	}
	api := newRequestErrorAPI(t, postOp())
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := api.Post(tt.path, "Content-Type: "+tt.contentType, strings.NewReader(tt.body))
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d: %s", rec.Code, http.StatusBadRequest, rec.Body.String())
			}
			body := decodeProblem(t, rec)
			if body["code"] != string(InvalidRequest) {
				t.Errorf("body.code = %v, want %q", body["code"], InvalidRequest)
			}
			if body["status"] != float64(http.StatusBadRequest) {
				t.Errorf("body.status = %v, want %d", body["status"], http.StatusBadRequest)
			}
			if _, ok := body["errors"]; ok {
				t.Errorf("body has errors %v, want none", body["errors"])
			}
			if strings.Contains(rec.Body.String(), secret) {
				t.Errorf("body leaks the input: %s", rec.Body.String())
			}
		})
	}
}

// TestRequestErrors_ValidBodyPasses は、正しいボディは検証を通ることを確かめる（上のテストの前提）。
func TestRequestErrors_ValidBodyPasses(t *testing.T) {
	api := newRequestErrorAPI(t, postOp())
	rec := api.Post("/test/1", "Content-Type: application/json", strings.NewReader(`{"name":"abcd"}`))
	if rec.Code >= 300 {
		t.Fatalf("status = %d, want 2xx: %s", rec.Code, rec.Body.String())
	}
}

// TestRequestErrors_LocationErrorStays422 は、New で作った位置の失敗は、422 のままになることを確かめる。
func TestRequestErrors_LocationErrorStays422(t *testing.T) {
	for _, c := range []Code{LowAccuracy, OutOfCampus, OutOfRange, PositionRejected} {
		t.Run(string(c), func(t *testing.T) {
			rec := serveErr(t, New(c, "location"))
			if rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnprocessableEntity)
			}
			if body := decodeProblem(t, rec); body["code"] != string(c) {
				t.Errorf("body.code = %v, want %q", body["code"], c)
			}
		})
	}
}

// responsesOf は、OpenAPI に載った op のレスポンスのステータスを返す。
func responsesOf(t *testing.T, api humatest.TestAPI, path, method string) map[string]json.RawMessage {
	t.Helper()
	spec, err := api.OpenAPI().MarshalJSON()
	if err != nil {
		t.Fatalf("marshal OpenAPI: %v", err)
	}
	var doc struct {
		Paths map[string]map[string]struct {
			Responses map[string]json.RawMessage `json:"responses"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(spec, &doc); err != nil {
		t.Fatalf("decode OpenAPI: %v", err)
	}
	return doc.Paths[path][strings.ToLower(method)].Responses
}

// TestDocumentRequestErrors は、Huma が自動で足す 422 を、OpenAPI では 400 に付け替えることを確かめる。
// Huma を更新して自動で足す 422 の扱いが変わったら、このテストが落ちる。
func TestDocumentRequestErrors(t *testing.T) {
	t.Run("Huma が足した 422 は 400 にする", func(t *testing.T) {
		api := newRequestErrorAPI(t, postOp())
		res := responsesOf(t, api, "/test/{id}", http.MethodPost)
		if _, ok := res["422"]; ok {
			t.Errorf("responses has 422, want none")
		}
		for _, s := range []string{"400", "403", "500"} {
			if _, ok := res[s]; !ok {
				t.Errorf("responses has no %s", s)
			}
		}
		if !strings.Contains(string(res["400"]), "ApiError") {
			t.Errorf("400 response does not use ApiError: %s", res["400"])
		}
	})

	t.Run("自分で入れた 422 は残す", func(t *testing.T) {
		op := postOp()
		op.Errors = []int{http.StatusUnprocessableEntity}
		api := newRequestErrorAPI(t, op)
		res := responsesOf(t, api, "/test/{id}", http.MethodPost)
		for _, s := range []string{"400", "422", "500"} {
			if _, ok := res[s]; !ok {
				t.Errorf("responses has no %s", s)
			}
		}
	})

	t.Run("op.Errors がなければ変えない", func(t *testing.T) {
		op := postOp()
		op.Errors = nil
		api := newRequestErrorAPI(t, op)
		res := responsesOf(t, api, "/test/{id}", http.MethodPost)
		if _, ok := res["default"]; !ok {
			t.Errorf("responses has no default")
		}
		for _, s := range []string{"400", "422"} {
			if _, ok := res[s]; ok {
				t.Errorf("responses has %s, want none", s)
			}
		}
	})
}
