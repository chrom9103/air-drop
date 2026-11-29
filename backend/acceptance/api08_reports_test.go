//go:build acceptance

package acceptance

// API-08: 通報（docs/api/v1/drops.md の POST /v1/drops/{id}/reports）
//   POST /v1/drops/{id}/reports
//
// 理由の選択肢は未決（DEC-07）。provisional_test.go の仮の値を使い、選択肢にない値の扱いは確かめない。
// 投稿停止中（403 suspended）は F2（第2段階）なので確かめない。

import (
	"net/http"
	"strings"
	"testing"

	"github.com/chrom9103/air-drop/backend/internal/problem"
)

func reportsPath(id string) string { return "/v1/drops/" + id + "/reports" }

var api08Report = endpoint{Method: http.MethodPost, Path: "/v1/drops/{id}/reports"}

func reportBody(detail any) map[string]any {
	return map[string]any{"reason": provisionalReportReason, "detail": detail}
}

func TestAPI08_OpenAPI(t *testing.T) {
	checkInOpenAPI(t, api08Report)
}

func TestAPI08_Auth(t *testing.T) {
	h := newHarness(t)
	author := h.newUser(poster("受け入れテスト作者"))
	id := h.insertDrop(dropSpec{Author: author})
	ep := endpoint{Method: http.MethodPost, Path: reportsPath(id), Body: reportBody(nil)}
	checkAuthRequired(t, h, ep)
	checkGuidelinesRequired(t, h, ep)
}

func TestAPI08_Report(t *testing.T) {
	h := newHarness(t)
	author := h.newUser(poster("受け入れテスト作者"))
	reporter := h.newUser(agreed())
	id := h.insertDrop(dropSpec{Author: author})
	h.insertCatch(reporter, id)
	h.addSensitive("受け入れテストの通報の補足")

	r := h.as(reporter, http.MethodPost, reportsPath(id), reportBody("受け入れテストの通報の補足"))
	expect2xx(t, r)
	if len(r.Body) > 0 {
		assertNoLeak(t, r, campusCenter)
	}

	var reason, detail, status string
	if err := h.queryRow(`select reason, detail, status from public.reports
		where drop_id = $1::uuid and reporter_id = $2::uuid`, id, reporter.ID).Scan(&reason, &detail, &status); err != nil {
		t.Fatalf("通報の行を読めません: %v", err)
	}
	if reason != provisionalReportReason || detail != "受け入れテストの通報の補足" || status != "open" {
		t.Errorf("通報の行が送った値と違います（reason = %q、status = %q）", reason, status)
	}

	// 通報したあとは、GET /v1/drops/{id} の is_reported が true になる（FE-19。開き直しても旗を塗りのままにする）。
	if body := h.as(reporter, http.MethodGet, dropPath(id), nil).object(t); body["is_reported"] != true {
		t.Errorf("通報したあとの is_reported = %v, want true", body["is_reported"])
	}

	// 同じ人が同じ Drop を何度も通報することはできない（code は未定なので 4xx を確かめる）。
	expect4xx(t, h.as(reporter, http.MethodPost, reportsPath(id), reportBody(nil)))
	if n := h.count(`select count(*) from public.reports where drop_id = $1::uuid`, id); n != 1 {
		t.Errorf("通報の行 = %d, want 1", n)
	}
}

// 補足は任意。
func TestAPI08_ReportWithoutDetail(t *testing.T) {
	h := newHarness(t)
	author := h.newUser(poster("受け入れテスト作者"))
	reporter := h.newUser(agreed())
	id := h.insertDrop(dropSpec{Author: author})
	h.insertCatch(reporter, id)

	expect2xx(t, h.as(reporter, http.MethodPost, reportsPath(id), map[string]any{"reason": provisionalReportReason}))
	if n := h.count(`select count(*) from public.reports where drop_id = $1::uuid and detail is null`, id); n != 1 {
		t.Error("補足なしの通報が、detail が null の行になっていません")
	}
}

func TestAPI08_InvalidBody(t *testing.T) {
	h := newHarness(t)
	author := h.newUser(poster("受け入れテスト作者"))
	reporter := h.newUser(agreed())
	id := h.insertDrop(dropSpec{Author: author})
	h.insertCatch(reporter, id)

	cases := []struct {
		name string
		body map[string]any
	}{
		{"理由がない", map[string]any{"detail": "受け入れテスト"}},
		{"理由が空", map[string]any{"reason": ""}},
		{"補足が 501 字", reportBody(strings.Repeat("あ", 501))},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			expectProblem(t, h.as(reporter, http.MethodPost, reportsPath(id), c.body), problem.InvalidRequest)
		})
	}
	// 500 字ちょうどは通報できる。
	expect2xx(t, h.as(reporter, http.MethodPost, reportsPath(id), reportBody(strings.Repeat("あ", 500))))
}

// 拾っていない・存在しない Drop は、存在を明かさない（推定。provisional_test.go）。
func TestAPI08_Unreachable(t *testing.T) {
	h := newHarness(t)
	author := h.newUser(poster("受け入れテスト作者"))
	reporter := h.newUser(agreed())
	notCaught := h.insertDrop(dropSpec{Author: author})

	// 対照：拾った Drop なら通報できる（ルートがないときの 404 で、このテストが通らないようにする）。
	caught := h.insertDrop(dropSpec{Author: author})
	h.insertCatch(reporter, caught)
	expect2xx(t, h.as(reporter, http.MethodPost, reportsPath(caught), reportBody(nil)))

	expectProblem(t, h.as(reporter, http.MethodPost, reportsPath(notCaught), reportBody(nil)), presumedReportUnreachableCode)
	expectProblem(t, h.as(reporter, http.MethodPost, reportsPath(newUUID()), reportBody(nil)), presumedReportUnreachableCode)
	if n := h.count(`select count(*) from public.reports where reporter_id = $1::uuid and drop_id <> $2::uuid`, reporter.ID, caught); n != 0 {
		t.Errorf("通報できないのに reports に %d 行あります", n)
	}
}
