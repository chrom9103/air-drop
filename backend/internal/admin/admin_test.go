package admin

import (
	"net/http"
	"slices"
	"strconv"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/chrom9103/air-drop/backend/internal/database"
	"github.com/chrom9103/air-drop/backend/internal/drop"
	"github.com/chrom9103/air-drop/backend/internal/problem"
	"github.com/chrom9103/air-drop/backend/internal/profile"
	"github.com/chrom9103/air-drop/backend/internal/testutil"
)

// newTestAPI は、本番と同じ設定とミドルウェア（testutil.NewHandlerAPI）で、同意済みの管理者として
// /v1/admin のエンドポイントを登録した API を作る。
// 認証・同意・管理者の確認（403 forbidden）と OpenAPI の共通の確認は internal/server の endpoints_test.go が行うので、
// ここでは書かない（docs/backend.md）。
func newTestAPI(t *testing.T) humatest.TestAPI {
	t.Helper()
	return newTestAPIWith(t, nil, nil, nil)
}

// newTestAPIWith は、newTestAPI と同じく同意済みの管理者として、DB と署名付き URL の発行を渡した API を作る。
// change が nil でなければ、登録する前に Handler を書き換える（今の時刻を固定するなど）。
func newTestAPIWith(t *testing.T, db database.DB, signer drop.ReadSigner, change func(*Handler)) humatest.TestAPI {
	t.Helper()
	p := testutil.AgreedProfile()
	p.Role = profile.RoleAdmin
	api := testutil.NewHandlerAPI(t, testutil.FixedProfile(p))
	h := New(db, signer)
	if change != nil {
		change(h)
	}
	h.Register(api)
	return api
}

// TestOpenAPI_Operations は、3つの操作が admin のタグと決めた operationId で OpenAPI に載り、
// 固有のエラー（resolve：404・409、delete：404）が宣言されていることを確かめる。
func TestOpenAPI_Operations(t *testing.T) {
	paths := newTestAPI(t).OpenAPI().Paths
	tests := []struct {
		name   string
		op     *huma.Operation
		id     string
		errors []int
	}{
		{"GET /v1/admin/reports", paths["/v1/admin/reports"].Get, "list-reports", nil},
		{"POST /v1/admin/reports/{id}/resolve", paths["/v1/admin/reports/{id}/resolve"].Post, "resolve-report", []int{http.StatusNotFound, http.StatusConflict}},
		{"DELETE /v1/admin/drops/{id}", paths["/v1/admin/drops/{id}"].Delete, "delete-drop-as-admin", []int{http.StatusNotFound}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.op == nil {
				t.Fatal("OpenAPI has no operation")
			}
			if tt.op.OperationID != tt.id {
				t.Errorf("operationId = %q, want %q", tt.op.OperationID, tt.id)
			}
			if !slices.Equal(tt.op.Tags, []string{"admin"}) {
				t.Errorf("tags = %v, want [admin]", tt.op.Tags)
			}
			for _, status := range tt.errors {
				if _, ok := tt.op.Responses[strconv.Itoa(status)]; !ok {
					t.Errorf("responses has no %d", status)
				}
			}
		})
	}
}

// TestOpenAPI_NoContent は、resolve・delete の成功が 204 No Content（本文なし）で OpenAPI に載ることを確かめる
// （docs/api/v1/admin.md）。
func TestOpenAPI_NoContent(t *testing.T) {
	paths := newTestAPI(t).OpenAPI().Paths
	for name, op := range map[string]*huma.Operation{
		"resolve": paths["/v1/admin/reports/{id}/resolve"].Post,
		"delete":  paths["/v1/admin/drops/{id}"].Delete,
	} {
		t.Run(name, func(t *testing.T) {
			resp, ok := op.Responses[strconv.Itoa(http.StatusNoContent)]
			if !ok {
				t.Fatalf("responses has no %d", http.StatusNoContent)
			}
			if len(resp.Content) != 0 {
				t.Errorf("204 response has content %v, want none", resp.Content)
			}
		})
	}
}

// TestOpenAPI_ReportItem は、通報の一覧の項目が仕様書（docs/api/v1/admin.md）のキーを持ち、
// 通報された Drop に投稿者の ID と正確な位置を含めないことを確かめる。
func TestOpenAPI_ReportItem(t *testing.T) {
	schemas := newTestAPI(t).OpenAPI().Components.Schemas.Map()
	tests := []struct {
		schema string
		keys   []string
	}{
		{"AdminReportItem", []string{"id", "reason", "detail", "created_at", "drop"}},
		{"AdminDrop", []string{"id", "display_name", "body_text", "image_url", "audio_url", "status", "report_count"}},
	}
	for _, tt := range tests {
		t.Run(tt.schema, func(t *testing.T) {
			s := schemas[tt.schema]
			if s == nil {
				t.Fatalf("OpenAPI has no %s", tt.schema)
			}
			for _, k := range tt.keys {
				if _, ok := s.Properties[k]; !ok {
					t.Errorf("%s has no %s", tt.schema, k)
				}
			}
			if len(s.Properties) != len(tt.keys) {
				t.Errorf("%s has %d properties, want %d（仕様書にないキーを足していないか）", tt.schema, len(s.Properties), len(tt.keys))
			}
			for _, k := range []string{"author_id", "location"} {
				if _, ok := s.Properties[k]; ok {
					t.Errorf("%s に %s があります（レスポンスに含めない）", tt.schema, k)
				}
			}
		})
	}
}

// TestOpenAPI_Enums は、選択肢（通報の理由・通報の状態・Drop の状態・対応）が enum として OpenAPI に載ることを確かめる。
// フロントの型はここから生成するので、選択肢の書き間違いや抜けを見つけられる。
func TestOpenAPI_Enums(t *testing.T) {
	doc := newTestAPI(t).OpenAPI()
	schemas := doc.Components.Schemas.Map()
	var statusParam *huma.Schema
	for _, p := range doc.Paths["/v1/admin/reports"].Get.Parameters {
		if p.Name == "status" && p.In == "query" {
			statusParam = p.Schema
		}
	}
	tests := []struct {
		name   string
		schema *huma.Schema
		want   []string
	}{
		{"通報の理由（DEC-07）", schemas["AdminReportItem"].Properties["reason"],
			[]string{"targets_person", "personal_info", "inappropriate_content", "copyright_violation", "spam", "other"}},
		{"Drop の状態", schemas["AdminDrop"].Properties["status"], []string{"active", "hidden"}},
		{"対応", schemas["ResolveReportRequest"].Properties["action"], []string{"hide", "dismiss"}},
		{"一覧の status", statusParam, []string{"open", "dismissed", "actioned"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.schema == nil {
				t.Fatal("OpenAPI has no schema")
			}
			got := make([]string, 0, len(tt.schema.Enum))
			for _, v := range tt.schema.Enum {
				s, _ := v.(string)
				got = append(got, s)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("enum = %v, want %v", got, tt.want)
			}
		})
	}
	if s := schemas["ResolveReportRequest"]; s == nil || !slices.Equal(s.Required, []string{"action"}) {
		t.Error("ResolveReportRequest は action を必須にしてください")
	}
}

// TestInputValidation は、骨組みで決めた入力の形（一覧の status の選択肢、対応の action の選択肢と必須、
// 通報の ID は整数、Drop の ID は UUID）を、ハンドラーに届く前に Huma の検証が 400 invalid_request で断ることを確かめる
// （docs/api/README.md §5）。
func TestInputValidation(t *testing.T) {
	tests := []struct {
		name string
		req  testutil.Request
	}{
		{"一覧：選択肢にない status", testutil.Request{Method: http.MethodGet, Path: "/v1/admin/reports?status=closed"}},
		{"対応：action がない", testutil.Request{Method: http.MethodPost, Path: "/v1/admin/reports/1/resolve", Body: `{}`}},
		{"対応：選択肢にない action", testutil.Request{Method: http.MethodPost, Path: "/v1/admin/reports/1/resolve", Body: `{"action":"delete"}`}},
		{"対応：通報の ID が整数でない", testutil.Request{Method: http.MethodPost, Path: "/v1/admin/reports/abc/resolve", Body: `{"action":"dismiss"}`}},
		{"削除：Drop の ID が UUID でない", testutil.Request{Method: http.MethodDelete, Path: "/v1/admin/drops/not-a-uuid"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutil.ExpectProblem(t, testutil.Send(t, newTestAPI(t), tt.req), problem.InvalidRequest)
		})
	}
}
