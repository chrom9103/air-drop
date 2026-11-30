package server

import (
	"encoding/json"
	"sort"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"

	"github.com/chrom9103/air-drop/backend/internal/apiconfig"
)

// このファイルは、どのレスポンスの型にも、投稿者・通報した人の ID と正確な位置が載っていないことを、
// OpenAPI（RegisterAll で登録したすべての操作）から確かめる（docs/api/README.md §3.2、QA-03）。
// 受け入れテスト（backend/acceptance の assertNoLeak）は実際の応答を確かめるが、CI では動かないので、
// 型に載った時点でここで気づけるようにする。新しいエンドポイントも自動で対象になる。

// leakedResponseKeys は、どのレスポンスの型にも載せてはいけないプロパティ。
// image_path・audio_path は Storage のパス（<user_id>/<uuid>.<拡張子>）で、投稿者の ID を含むため。
var leakedResponseKeys = map[string]bool{
	"author_id":        true,
	"reporter_id":      true,
	"reviewed_by":      true,
	"user_id":          true,
	"location":         true,
	"display_location": true,
	"accuracy_m":       true,
	"image_path":       true,
	"audio_path":       true,
}

// requestOnlySchemas は、リクエストにだけ使い、レスポンスに載せてはいけない型。
// Position は利用者の正確な位置（緯度・経度・誤差）。
var requestOnlySchemas = map[string]bool{"Position": true}

const schemaRefPrefix = "#/components/schemas/"

// responseSpec は、OpenAPI のうち、このテストで読むところだけ。
type responseSpec struct {
	Paths map[string]map[string]struct {
		Responses map[string]struct {
			Content map[string]struct {
				Schema json.RawMessage `json:"schema"`
			} `json:"content"`
		} `json:"responses"`
	} `json:"paths"`
	Components struct {
		Schemas map[string]json.RawMessage `json:"schemas"`
	} `json:"components"`
}

func loadResponseSpec(t *testing.T) responseSpec {
	t.Helper()
	api := humachi.New(chi.NewRouter(), apiconfig.Config())
	RegisterAll(api, Deps{})
	b, err := api.OpenAPI().MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	var spec responseSpec
	if err := json.Unmarshal(b, &spec); err != nil {
		t.Fatal(err)
	}
	return spec
}

// schemaWalker は、型を $ref もたどって調べ、見つけた問題を path ごとに集める。
type schemaWalker struct {
	schemas  map[string]json.RawMessage
	visited  map[string]bool
	problems map[string]bool
}

func (w *schemaWalker) walk(raw json.RawMessage, path string) {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		w.problems[path+": 型を読めません"] = true
		return
	}
	w.walkValue(v, path)
}

func (w *schemaWalker) walkValue(v any, path string) {
	switch x := v.(type) {
	case []any:
		for _, child := range x {
			w.walkValue(child, path)
		}
	case map[string]any:
		if ref, ok := x["$ref"].(string); ok && strings.HasPrefix(ref, schemaRefPrefix) {
			name := strings.TrimPrefix(ref, schemaRefPrefix)
			if requestOnlySchemas[name] {
				w.problems[path+": "+name+" の型が載っています"] = true
			}
			if !w.visited[name] {
				w.visited[name] = true
				if raw, ok := w.schemas[name]; ok {
					w.walk(raw, name)
				}
			}
		}
		if props, ok := x["properties"].(map[string]any); ok {
			for key, child := range props {
				if leakedResponseKeys[key] {
					w.problems[path+": "+key+" が載っています"] = true
				}
				w.walkValue(child, path+"."+key)
			}
		}
		for _, key := range []string{"items", "additionalProperties", "allOf", "anyOf", "oneOf"} {
			if child, ok := x[key]; ok {
				w.walkValue(child, path)
			}
		}
	}
}

func TestResponses_NoAuthorIDOrExactPosition(t *testing.T) {
	spec := loadResponseSpec(t)
	w := &schemaWalker{
		schemas:  spec.Components.Schemas,
		visited:  map[string]bool{},
		problems: map[string]bool{},
	}
	responses := 0
	for p, item := range spec.Paths {
		for method, op := range item {
			for status, res := range op.Responses {
				for _, media := range res.Content {
					if len(media.Schema) == 0 {
						continue
					}
					responses++
					w.walk(media.Schema, strings.ToUpper(method)+" "+p+" "+status)
				}
			}
		}
	}
	// 対照：レスポンスの型を 1 つも読めていなければ、何も確かめていない。
	if responses == 0 || len(w.visited) == 0 {
		t.Fatal("レスポンスの型を読めていません")
	}
	problems := make([]string, 0, len(w.problems))
	for p := range w.problems {
		problems = append(problems, p)
	}
	sort.Strings(problems)
	for _, p := range problems {
		t.Error(p)
	}
}

// TestResponses_WalkerFindsLeaks は、上のテストの調べ方が、ネストした型・配列・$ref の先の問題を見つけることを確かめる。
func TestResponses_WalkerFindsLeaks(t *testing.T) {
	schemas := map[string]json.RawMessage{
		"Item":     json.RawMessage(`{"type":"object","properties":{"drop":{"$ref":"#/components/schemas/Inner"}}}`),
		"Inner":    json.RawMessage(`{"type":"object","properties":{"author_id":{"type":"string"},"where":{"$ref":"#/components/schemas/Position"}}}`),
		"Position": json.RawMessage(`{"type":"object","properties":{"accuracy_m":{"type":"number"}}}`),
	}
	w := &schemaWalker{schemas: schemas, visited: map[string]bool{}, problems: map[string]bool{}}
	w.walk(json.RawMessage(`{"type":"object","properties":{"items":{"type":"array","items":{"$ref":"#/components/schemas/Item"}}}}`), "GET /x 200")

	want := []string{
		"Inner: author_id が載っています",
		"Inner.where: Position の型が載っています",
		"Position: accuracy_m が載っています",
	}
	for _, p := range want {
		if !w.problems[p] {
			t.Errorf("%q を見つけていません（見つけたもの: %v）", p, w.problems)
		}
	}
}
