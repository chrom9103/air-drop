package drop

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/humatest"

	"github.com/chrom9103/air-drop/backend/internal/database"
	"github.com/chrom9103/air-drop/backend/internal/location"
	"github.com/chrom9103/air-drop/backend/internal/problem"
	"github.com/chrom9103/air-drop/backend/internal/testutil"
)

// testLocation は、位置の確認のしきい値。仕様書の案の値（誤差 50m、秒速 10m。DEC-06 で決める）と同じにする。
var testLocation = location.Config{MaxAccuracyM: 50, MaxSpeedMPS: 10}

// testBlurRadiusM は、ぼかす幅。仮の値（5m、docs/db.md §4.6）と同じにする。
const testBlurRadiusM = 5

// newTestAPI は、本番と同じ設定とミドルウェア（testutil.NewHandlerAPI）で、同意済みでニックネームのある利用者
// （Drop を置く条件 auth.Poster も満たす）として
// /v1/drops を登録した API を作る。db には、統合テストなら testutil.NewTx(t) のトランザクションを渡す。
// 認証・同意・OpenAPI の共通の確認は internal/server の endpoints_test.go が行うので、ここでは書かない（docs/backend.md）。
func newTestAPI(t *testing.T, db database.DB, signer ReadSigner) humatest.TestAPI {
	t.Helper()
	return newTestAPIWith(t, db, signer, nil)
}

// newTestAPIWith は、newTestAPI と同じ API を、Handler を change で変えてから登録して作る（時刻の固定など）。
func newTestAPIWith(t *testing.T, db database.DB, signer ReadSigner, change func(*Handler)) humatest.TestAPI {
	t.Helper()
	p := testutil.AgreedProfile()
	nickname := testNickname
	p.Nickname = &nickname
	api := testutil.NewHandlerAPI(t, testutil.FixedProfile(p))
	blurrer, err := location.NewBlurrer(testBlurRadiusM)
	if err != nil {
		t.Fatal(err)
	}
	h := New(db, location.NewChecker(testLocation), blurrer, signer)
	if change != nil {
		change(h)
	}
	h.Register(api)
	return api
}

// TestOpenAPI_DeclaredErrors は、このエンドポイントに固有のエラー（置く：422、拾う：404・422、読む：404、O2：404・409・422、
// 削除：403・404、通報：404・409）が OpenAPI に載ることを確かめる。
func TestOpenAPI_DeclaredErrors(t *testing.T) {
	paths := newTestAPI(t, nil, nil).OpenAPI().Paths
	tests := []struct {
		name string
		op   *huma.Operation
		want []int
	}{
		{"POST /v1/drops", paths["/v1/drops"].Post, []int{http.StatusUnprocessableEntity}},
		{"POST /v1/drops/{id}/catch", paths["/v1/drops/{id}/catch"].Post, []int{http.StatusNotFound, http.StatusUnprocessableEntity}},
		{"GET /v1/drops/{id}", paths["/v1/drops/{id}"].Get, []int{http.StatusNotFound}},
		{"POST /v1/drops/{id}/o2", paths["/v1/drops/{id}/o2"].Post, []int{http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity}},
		{"DELETE /v1/drops/{id}", paths["/v1/drops/{id}"].Delete, []int{http.StatusForbidden, http.StatusNotFound}},
		{"POST /v1/drops/{id}/reports", paths["/v1/drops/{id}/reports"].Post, []int{http.StatusNotFound, http.StatusConflict}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, s := range tt.want {
				if _, ok := tt.op.Responses[strconv.Itoa(s)]; !ok {
					t.Errorf("responses has no %d", s)
				}
			}
		})
	}
}

// TestInputValidation は、骨組みで決めた入力の形（UUID の ID、置く・拾う・O2 を送るときの position は必須、
// 置くときの本文の 140 字と音声の長さ（1ms〜15 秒）、一覧の位置の範囲と3つ揃えること、通報の理由の選択肢と補足の 500 字）を、
// ハンドラーに届く前に Huma の検証が 400 invalid_request で断ることを確かめる（docs/api/README.md §5）。
func TestInputValidation(t *testing.T) {
	const id = "0b7e3f5a-1c2d-4e5f-8a9b-0c1d2e3f4a5b"
	tests := []struct {
		name string
		req  testutil.Request
	}{
		{"置く：position がない", testutil.Request{Method: http.MethodPost, Path: "/v1/drops", Body: `{"body_text":"本文"}`}},
		{"置く：緯度が範囲外", testutil.Request{Method: http.MethodPost, Path: "/v1/drops",
			Body: `{"position":{"lat":91,"lng":139.4025,"accuracy_m":10},"body_text":"本文"}`}},
		{"置く：本文が 141 字", testutil.Request{Method: http.MethodPost, Path: "/v1/drops",
			Body: `{"position":{"lat":35.5667,"lng":139.4025,"accuracy_m":10},"body_text":"` + strings.Repeat("あ", 141) + `"}`}},
		{"置く：音声が 15 秒を超える", testutil.Request{Method: http.MethodPost, Path: "/v1/drops",
			Body: `{"position":{"lat":35.5667,"lng":139.4025,"accuracy_m":10},"audio_path":"a/b.ogg","audio_duration_ms":15001}`}},
		{"置く：音声の長さが 0", testutil.Request{Method: http.MethodPost, Path: "/v1/drops",
			Body: `{"position":{"lat":35.5667,"lng":139.4025,"accuracy_m":10},"audio_path":"a/b.ogg","audio_duration_ms":0}`}},
		{"置く：音声の長さが負", testutil.Request{Method: http.MethodPost, Path: "/v1/drops",
			Body: `{"position":{"lat":35.5667,"lng":139.4025,"accuracy_m":10},"audio_path":"a/b.ogg","audio_duration_ms":-5}`}},
		{"読む：ID が UUID でない", testutil.Request{Method: http.MethodGet, Path: "/v1/drops/not-a-uuid"}},
		{"拾う：ID が UUID でない", testutil.Request{Method: http.MethodPost, Path: "/v1/drops/not-a-uuid/catch",
			Body: `{"position":{"lat":35.5667,"lng":139.4025,"accuracy_m":10}}`}},
		{"拾う：position がない", testutil.Request{Method: http.MethodPost, Path: "/v1/drops/" + id + "/catch", Body: `{}`}},
		{"拾う：緯度が範囲外", testutil.Request{Method: http.MethodPost, Path: "/v1/drops/" + id + "/catch",
			Body: `{"position":{"lat":91,"lng":139.4025,"accuracy_m":10}}`}},
		{"O2：ID が UUID でない", testutil.Request{Method: http.MethodPost, Path: "/v1/drops/not-a-uuid/o2",
			Body: `{"position":{"lat":35.5667,"lng":139.4025,"accuracy_m":10}}`}},
		{"O2：position がない", testutil.Request{Method: http.MethodPost, Path: "/v1/drops/" + id + "/o2", Body: `{}`}},
		{"O2：緯度が範囲外", testutil.Request{Method: http.MethodPost, Path: "/v1/drops/" + id + "/o2",
			Body: `{"position":{"lat":91,"lng":139.4025,"accuracy_m":10}}`}},
		{"拾った一覧：緯度が範囲外", testutil.Request{Method: http.MethodGet, Path: "/v1/me/catches?lat=91&lng=139.4025&accuracy_m=10"}},
		{"拾った一覧：誤差が負", testutil.Request{Method: http.MethodGet, Path: "/v1/me/catches?lat=35.5667&lng=139.4025&accuracy_m=-1"}},
		{"拾った一覧：緯度が数でない", testutil.Request{Method: http.MethodGet, Path: "/v1/me/catches?lat=north&lng=139.4025&accuracy_m=10"}},
		{"拾った一覧：位置の一部だけ", testutil.Request{Method: http.MethodGet, Path: "/v1/me/catches?lat=35.5667&lng=139.4025"}},
		{"自分の一覧：緯度が範囲外", testutil.Request{Method: http.MethodGet, Path: "/v1/me/drops?lat=91&lng=139.4025&accuracy_m=10"}},
		{"自分の一覧：誤差が負", testutil.Request{Method: http.MethodGet, Path: "/v1/me/drops?lat=35.5667&lng=139.4025&accuracy_m=-1"}},
		{"自分の一覧：位置の一部だけ", testutil.Request{Method: http.MethodGet, Path: "/v1/me/drops?accuracy_m=10"}},
		{"削除：ID が UUID でない", testutil.Request{Method: http.MethodDelete, Path: "/v1/drops/not-a-uuid"}},
		{"通報：ID が UUID でない", testutil.Request{Method: http.MethodPost, Path: "/v1/drops/not-a-uuid/reports",
			Body: `{"reason":"targets_person"}`}},
		{"通報：reason がない", testutil.Request{Method: http.MethodPost, Path: "/v1/drops/" + id + "/reports", Body: `{"detail":"補足"}`}},
		{"通報：reason が空", testutil.Request{Method: http.MethodPost, Path: "/v1/drops/" + id + "/reports", Body: `{"reason":""}`}},
		{"通報：選択肢にない reason", testutil.Request{Method: http.MethodPost, Path: "/v1/drops/" + id + "/reports",
			Body: `{"reason":"dislike"}`}},
		{"通報：補足が 501 字", testutil.Request{Method: http.MethodPost, Path: "/v1/drops/" + id + "/reports",
			Body: `{"reason":"targets_person","detail":"` + strings.Repeat("あ", 501) + `"}`}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := testutil.Send(t, newTestAPI(t, nil, nil), tt.req)
			testutil.ExpectProblem(t, rec, problem.InvalidRequest)
		})
	}
}

// TestOpenAPI_ListItemsNotNullable は、一覧の items が null を許さない配列として OpenAPI に載ることを確かめる。
// Huma は既定でスライスを null も許す型にするので、nullable:"false" を外すとフロントの型が DropListItem[] | null に戻る。
func TestOpenAPI_ListItemsNotNullable(t *testing.T) {
	schemas := newTestAPI(t, nil, nil).OpenAPI().Components.Schemas.Map()
	for _, name := range []string{"CatchList", "MyDropList"} {
		t.Run(name, func(t *testing.T) {
			s, ok := schemas[name]
			if !ok {
				t.Fatalf("OpenAPI has no schema %s", name)
			}
			items := s.Properties["items"]
			if items == nil || items.Type != huma.TypeArray || items.Nullable {
				t.Errorf("%s.items は null を許さない配列にしてください", name)
			}
		})
	}
}

// TestOpenAPI_PlaceCreated は、置いたときの成功のステータスが 201 として OpenAPI に載ることを確かめる。
func TestOpenAPI_PlaceCreated(t *testing.T) {
	op := newTestAPI(t, nil, nil).OpenAPI().Paths["/v1/drops"].Post
	if _, ok := op.Responses[strconv.Itoa(http.StatusCreated)]; !ok {
		t.Errorf("responses has no %d", http.StatusCreated)
	}
}

// TestOpenAPI_DeleteNoContent は、削除の成功のステータスが 204（仮。docs/api/v1/drops.md）として OpenAPI に載ることを確かめる。
func TestOpenAPI_DeleteNoContent(t *testing.T) {
	op := newTestAPI(t, nil, nil).OpenAPI().Paths["/v1/drops/{id}"].Delete
	if _, ok := op.Responses[strconv.Itoa(http.StatusNoContent)]; !ok {
		t.Errorf("responses has no %d", http.StatusNoContent)
	}
}

// TestOpenAPI_ReportNoContent は、通報の成功のステータスが 204（仮。docs/api/v1/drops.md）として OpenAPI に載ることを確かめる。
func TestOpenAPI_ReportNoContent(t *testing.T) {
	op := newTestAPI(t, nil, nil).OpenAPI().Paths["/v1/drops/{id}/reports"].Post
	if _, ok := op.Responses[strconv.Itoa(http.StatusNoContent)]; !ok {
		t.Errorf("responses has no %d", http.StatusNoContent)
	}
}

// TestOpenAPI_ReportRequest は、通報の理由が DEC-07 の6種類の enum として OpenAPI に載り、補足が任意で 500 字までであることを確かめる。
// フロントの型（ReportRequestReason）はここから生成するので、選択肢の書き間違いや抜けを見つけられる。
func TestOpenAPI_ReportRequest(t *testing.T) {
	s := newTestAPI(t, nil, nil).OpenAPI().Components.Schemas.Map()["ReportRequest"]
	if s == nil {
		t.Fatal("OpenAPI has no ReportRequest")
	}
	want := []string{"targets_person", "personal_info", "inappropriate_content", "copyright_violation", "spam", "other"}
	reason := s.Properties["reason"]
	if reason == nil || len(reason.Enum) != len(want) {
		t.Fatalf("ReportRequest.reason は %d 種類の enum にしてください", len(want))
	}
	for i, w := range want {
		if reason.Enum[i] != w {
			t.Errorf("reason.Enum[%d] = %v, want %s", i, reason.Enum[i], w)
		}
	}
	if !slices.Equal(s.Required, []string{"reason"}) {
		t.Errorf("ReportRequest.required = %v, want [reason]", s.Required)
	}
	detail := s.Properties["detail"]
	if detail == nil || detail.MaxLength == nil || *detail.MaxLength != 500 {
		t.Error("ReportRequest.detail は maxLength 500 にしてください")
	}
}

// TestOpenAPI_MyDropItem は、自分の Drop の一覧の項目が、拾った一覧の項目（DropListItem）に status を足した形で載ることを確かめる。
// 埋め込んだ DropListItem を Huma が展開しないと（公開されていない型にするなど）、status だけの型になる。
func TestOpenAPI_MyDropItem(t *testing.T) {
	schemas := newTestAPI(t, nil, nil).OpenAPI().Components.Schemas.Map()
	item, list := schemas["MyDropItem"], schemas["DropListItem"]
	if item == nil || list == nil {
		t.Fatal("OpenAPI has no MyDropItem or DropListItem")
	}
	for name := range list.Properties {
		if _, ok := item.Properties[name]; !ok {
			t.Errorf("MyDropItem has no %s", name)
		}
	}
	status := item.Properties["status"]
	if status == nil || len(status.Enum) != 2 || status.Enum[0] != "active" || status.Enum[1] != "hidden" {
		t.Errorf("MyDropItem.status は active・hidden の enum にしてください")
	}
	if len(item.Properties) != len(list.Properties)+1 {
		t.Errorf("MyDropItem の項目は DropListItem と status だけにしてください（%d 個）", len(item.Properties))
	}
}
