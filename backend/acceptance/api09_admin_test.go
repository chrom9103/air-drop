//go:build acceptance

package acceptance

// API-09: 管理用 API（docs/api/v1/admin.md）
//   GET    /v1/admin/reports
//   POST   /v1/admin/reports/{id}/resolve
//   DELETE /v1/admin/drops/{id}
//
// 開発用 Supabase は公開環境と共有なので、通報の一覧には他の人の通報も入りうる。
// 一覧はテストで作った通報の ID で引いて確かめる。

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/chrom9103/air-drop/backend/internal/problem"
)

func resolvePath(reportID int64) string { return fmt.Sprintf("/v1/admin/reports/%d/resolve", reportID) }
func adminDropPath(id string) string    { return "/v1/admin/drops/" + id }

var (
	api09List    = endpoint{Method: http.MethodGet, Path: "/v1/admin/reports"}
	api09Resolve = endpoint{Method: http.MethodPost, Path: "/v1/admin/reports/{id}/resolve"}
	api09Delete  = endpoint{Method: http.MethodDelete, Path: "/v1/admin/drops/{id}"}
)

func TestAPI09_OpenAPI(t *testing.T) {
	checkInOpenAPI(t, api09List, api09Resolve, api09Delete)
}

func TestAPI09_Auth(t *testing.T) {
	h := newHarness(t)
	author := h.newUser(poster("受け入れテスト作者"))
	reporter := h.newUser(agreed())
	id := h.insertDrop(dropSpec{Author: author})
	reportID := h.insertReport(id, reporter, "open")
	eps := []endpoint{
		{Method: http.MethodGet, Path: "/v1/admin/reports?status=open"},
		{Method: http.MethodPost, Path: resolvePath(reportID), Body: map[string]any{"action": "dismiss"}},
		{Method: http.MethodDelete, Path: adminDropPath(id)},
	}
	checkAuthRequired(t, h, eps...)
	checkGuidelinesRequired(t, h, eps...)
	checkAdminOnly(t, h, eps...)

	// 一般の利用者が試しても、何も変わらない。
	if !h.dropExists(id) {
		t.Error("一般の利用者が Drop を削除できてしまいました")
	}
	if n := h.count(`select count(*) from public.reports where id = $1 and status = 'open'`, reportID); n != 1 {
		t.Error("一般の利用者が通報に対応できてしまいました")
	}
}

// adminReports は、通報の一覧を読み、通報の ID で引けるようにする。
func adminReports(t *testing.T, h *harness, admin user, query string) map[int64]map[string]any {
	t.Helper()
	r := h.as(admin, http.MethodGet, "/v1/admin/reports"+query, nil)
	expectStatus(t, r, http.StatusOK)
	assertNoLeak(t, r, campusCenter)
	m := map[int64]map[string]any{}
	for _, it := range listItems(t, r) {
		if id, ok := it["id"].(float64); ok {
			m[int64(id)] = it
		}
	}
	return m
}

func TestAPI09_ListReports(t *testing.T) {
	h := newHarness(t)
	admin := h.newUser(poster("受け入れテスト運営"), asAdmin())
	author := h.newUser(poster("受け入れテスト作者"))
	b := h.newUser(agreed())
	c := h.newUser(agreed())

	reported := h.insertDrop(dropSpec{Author: author, BodyText: "受け入れテストの通報された本文", DisplayName: "受け入れテストの名札"})
	open1 := h.insertReport(reported, b, "open")
	open2 := h.insertReport(reported, c, "open")
	// report_count は未対応の通報だけを数えるので、問題なしにした通報は数えない（#179）。
	h.insertReport(reported, h.newUser(agreed()), "dismissed")
	other := h.insertDrop(dropSpec{Author: author})
	dismissed := h.insertReport(other, b, "dismissed")

	openItems := adminReports(t, h, admin, "?status=open")
	for _, id := range []int64{open1, open2} {
		it, ok := openItems[id]
		if !ok {
			t.Fatalf("status=open の一覧に、未対応の通報 %d がありません", id)
		}
		assertKeysPresent(t, it, "id", "reason", "detail", "created_at", "drop")
		if it["reason"] != provisionalReportReason {
			t.Errorf("reason = %v, want %s", it["reason"], provisionalReportReason)
		}
		parseTime(t, it["created_at"])
		drop, _ := it["drop"].(map[string]any)
		assertKeysPresent(t, drop, "id", "display_name", "body_text", "image_url", "audio_url", "status", "report_count")
		if drop["id"] != reported || drop["display_name"] != "受け入れテストの名札" ||
			drop["body_text"] != "受け入れテストの通報された本文" || drop["status"] != "active" {
			t.Error("通報の drop が、通報された Drop と合いません")
		}
		if n, _ := drop["report_count"].(float64); n != 2 {
			t.Errorf("drop.report_count = %v, want 2（未対応の通報だけを数える）", drop["report_count"])
		}
	}
	if _, ok := openItems[dismissed]; ok {
		t.Error("status=open の一覧に、問題なしにした通報があります")
	}

	dismissedItems := adminReports(t, h, admin, "?status=dismissed")
	if _, ok := dismissedItems[dismissed]; !ok {
		t.Error("status=dismissed の一覧に、問題なしにした通報がありません")
	}
	if _, ok := dismissedItems[open1]; ok {
		t.Error("status=dismissed の一覧に、未対応の通報があります")
	}
}

// hide で Drop を非表示にし、同じ Drop への未対応の通報をまとめて actioned にする。
func TestAPI09_ResolveHide(t *testing.T) {
	h := newHarness(t)
	admin := h.newUser(poster("受け入れテスト運営"), asAdmin())
	author := h.newUser(poster("受け入れテスト作者"))
	b := h.newUser(agreed())
	c := h.newUser(agreed())
	id := h.insertDrop(dropSpec{Author: author})
	r1 := h.insertReport(id, b, "open")
	r2 := h.insertReport(id, c, "open")

	expect2xx(t, h.as(admin, http.MethodPost, resolvePath(r1), map[string]any{"action": "hide"}))

	if n := h.count(`select count(*) from public.drops
		where id = $1::uuid and status = 'hidden' and hidden_at is not null`, id); n != 1 {
		t.Error("Drop が非表示（status = hidden、hidden_at あり）になっていません")
	}
	if n := h.count(`select count(*) from public.drop_markers where drop_id = $1::uuid`, id); n != 0 {
		t.Error("非表示にしたのに、光の粒（drop_markers）が残っています")
	}
	for _, rid := range []int64{r1, r2} {
		if n := h.count(`select count(*) from public.reports where id = $1 and status = 'actioned'`, rid); n != 1 {
			t.Errorf("通報 %d が actioned になっていません", rid)
		}
	}
	if n := h.count(`select count(*) from public.reports
		where id = $1 and reviewed_by = $2::uuid and reviewed_at is not null`, r1, admin.ID); n != 1 {
		t.Error("対応した通報に reviewed_by・reviewed_at が記録されていません")
	}
}

// dismiss は、その通報を問題なしにする。Drop は表示したまま。
func TestAPI09_ResolveDismiss(t *testing.T) {
	h := newHarness(t)
	admin := h.newUser(poster("受け入れテスト運営"), asAdmin())
	author := h.newUser(poster("受け入れテスト作者"))
	b := h.newUser(agreed())
	id := h.insertDrop(dropSpec{Author: author})
	rid := h.insertReport(id, b, "open")

	expect2xx(t, h.as(admin, http.MethodPost, resolvePath(rid), map[string]any{"action": "dismiss"}))

	if n := h.count(`select count(*) from public.reports
		where id = $1 and status = 'dismissed' and reviewed_by = $2::uuid and reviewed_at is not null`, rid, admin.ID); n != 1 {
		t.Error("通報が dismissed になっていないか、reviewed_by・reviewed_at が記録されていません")
	}
	if n := h.count(`select count(*) from public.drops where id = $1::uuid and status = 'active'`, id); n != 1 {
		t.Error("問題なしにしたのに、Drop が active ではありません")
	}
}

func TestAPI09_ResolveInvalid(t *testing.T) {
	h := newHarness(t)
	admin := h.newUser(poster("受け入れテスト運営"), asAdmin())
	author := h.newUser(poster("受け入れテスト作者"))
	b := h.newUser(agreed())
	rid := h.insertReport(h.insertDrop(dropSpec{Author: author}), b, "open")

	expectProblem(t, h.as(admin, http.MethodPost, resolvePath(rid), map[string]any{"action": "delete"}), problem.InvalidRequest)
	expectProblem(t, h.as(admin, http.MethodPost, resolvePath(rid), map[string]any{}), problem.InvalidRequest)
	expectProblem(t, h.as(admin, http.MethodPost, resolvePath(9_000_000_000_000), map[string]any{"action": "dismiss"}), presumedAdminMissingCode)
	if n := h.count(`select count(*) from public.reports where id = $1 and status = 'open'`, rid); n != 1 {
		t.Error("断ったリクエストで通報の状態が変わりました")
	}
}

// 通報がなくても、運営は Drop を削除できる。
func TestAPI09_DeleteDrop(t *testing.T) {
	h := newHarness(t)
	admin := h.newUser(poster("受け入れテスト運営"), asAdmin())
	author := h.newUser(poster("受け入れテスト作者"))
	id := h.insertDrop(dropSpec{Author: author})

	expect2xx(t, h.as(admin, http.MethodDelete, adminDropPath(id), nil))
	if h.dropExists(id) {
		t.Error("運営が削除したのに drops の行が残っています")
	}
	expectProblem(t, h.as(admin, http.MethodDelete, adminDropPath(newUUID()), nil), presumedAdminMissingCode)

	// 非表示のもの・寿命が尽きて定期の削除を待っているものも削除する（#181）。
	for name, spec := range map[string]dropSpec{
		"非表示":      {Author: author, Hidden: true},
		"寿命が尽きた":   {Author: author, ExpiresIn: -time.Minute},
		"非表示で寿命切れ": {Author: author, Hidden: true, ExpiresIn: -time.Minute},
	} {
		id := h.insertDrop(spec)
		expect2xx(t, h.as(admin, http.MethodDelete, adminDropPath(id), nil))
		if h.dropExists(id) {
			t.Errorf("%sの Drop を運営が削除したのに、drops の行が残っています", name)
		}
	}
}

// reportReview は、通報の状態と、対応した管理者・時刻を1つの文字列にして返す（断ったリクエストで変わっていないかを比べる）。
func reportReview(t *testing.T, h *harness, reportID int64) string {
	t.Helper()
	var v string
	if err := h.queryRow(`select status || '|' || coalesce(reviewed_by::text, '') || '|' || coalesce(reviewed_at::text, '')
		from public.reports where id = $1`, reportID).Scan(&v); err != nil {
		t.Fatalf("通報 %d を読めません: %v", reportID, err)
	}
	return v
}

// 対応済みの通報にもう一度対応すると 409 already_resolved で、何も変わらない。
// 別の管理者が試しても、通報の状態と、最初に対応した管理者・時刻はそのまま（#180）。
func TestAPI09_ResolveTwice(t *testing.T) {
	h := newHarness(t)
	admin := h.newUser(poster("受け入れテスト運営"), asAdmin())
	other := h.newUser(poster("受け入れテスト運営二"), asAdmin())
	author := h.newUser(poster("受け入れテスト作者"))
	b := h.newUser(agreed())
	c := h.newUser(agreed())

	dismissed := h.insertDrop(dropSpec{Author: author})
	rd := h.insertReport(dismissed, b, "open")
	expect2xx(t, h.as(admin, http.MethodPost, resolvePath(rd), map[string]any{"action": "dismiss"}))
	before := reportReview(t, h, rd)
	expectProblem(t, h.as(other, http.MethodPost, resolvePath(rd), map[string]any{"action": "hide"}), problem.AlreadyResolved)
	if after := reportReview(t, h, rd); after != before {
		t.Errorf("断ったリクエストで、問題なしにした通報が変わりました（%s → %s）", before, after)
	}
	if n := h.count(`select count(*) from public.drops where id = $1::uuid and status = 'active'`, dismissed); n != 1 {
		t.Error("断ったリクエストで、問題なしにした Drop が非表示になりました")
	}

	hidden := h.insertDrop(dropSpec{Author: author})
	rh := h.insertReport(hidden, c, "open")
	expect2xx(t, h.as(admin, http.MethodPost, resolvePath(rh), map[string]any{"action": "hide"}))
	before = reportReview(t, h, rh)
	expectProblem(t, h.as(other, http.MethodPost, resolvePath(rh), map[string]any{"action": "dismiss"}), problem.AlreadyResolved)
	if after := reportReview(t, h, rh); after != before {
		t.Errorf("断ったリクエストで、非表示にした通報が変わりました（%s → %s）", before, after)
	}
	if n := h.count(`select count(*) from public.drops where id = $1::uuid and status = 'hidden'`, hidden); n != 1 {
		t.Error("断ったリクエストで、非表示にした Drop が表示に戻りました")
	}
}

// 通報で非表示になった Drop を問題なしにすると、同じ Drop への未対応の通報もまとめて問題なしにし、
// 寿命が残っていれば表示に戻す（光の粒も戻る）。寿命が尽きていれば戻さない（#180）。
// 光の粒を作り直すのは DB のトリガー（DB-13）なので、DB-13 を適用するまで通らない。
func TestAPI09_ResolveDismissRestores(t *testing.T) {
	h := newHarness(t)
	admin := h.newUser(poster("受け入れテスト運営"), asAdmin())
	author := h.newUser(poster("受け入れテスト作者"))
	reporters := []user{h.newUser(agreed()), h.newUser(agreed()), h.newUser(agreed())}

	t.Run("寿命が残っている", func(t *testing.T) {
		id := h.insertDrop(dropSpec{Author: author, Hidden: true})
		var rids []int64
		for _, r := range reporters {
			rids = append(rids, h.insertReport(id, r, "open"))
		}
		expiresAt := dropExpiresAt(t, h, id)

		expect2xx(t, h.as(admin, http.MethodPost, resolvePath(rids[0]), map[string]any{"action": "dismiss"}))

		for _, rid := range rids {
			if n := h.count(`select count(*) from public.reports where id = $1 and status = 'dismissed'`, rid); n != 1 {
				t.Errorf("通報 %d が dismissed になっていません", rid)
			}
		}
		if n := h.count(`select count(*) from public.drops
			where id = $1::uuid and status = 'active' and hidden_at is null`, id); n != 1 {
			t.Error("Drop が表示（status = active、hidden_at なし）に戻っていません")
		}
		if got := dropExpiresAt(t, h, id); got != expiresAt {
			t.Errorf("表示に戻したときに寿命が変わりました（%s → %s）。寿命は延ばさない", expiresAt, got)
		}
		if n := h.count(`select count(*) from public.reports
			where id = $1 and reviewed_by = $2::uuid and reviewed_at is not null`, rids[0], admin.ID); n != 1 {
			t.Error("対応した通報に reviewed_by・reviewed_at が記録されていません")
		}
		if n := h.count(`select count(*) from public.drop_markers where drop_id = $1::uuid`, id); n != 1 {
			t.Error("表示に戻したのに、光の粒（drop_markers）がありません")
		}
	})

	t.Run("寿命が尽きている", func(t *testing.T) {
		id := h.insertDrop(dropSpec{Author: author, Hidden: true, ExpiresIn: -time.Minute})
		rid := h.insertReport(id, reporters[0], "open")
		expiresAt := dropExpiresAt(t, h, id)

		expect2xx(t, h.as(admin, http.MethodPost, resolvePath(rid), map[string]any{"action": "dismiss"}))

		if n := h.count(`select count(*) from public.reports
			where id = $1 and status = 'dismissed' and reviewed_by = $2::uuid and reviewed_at is not null`, rid, admin.ID); n != 1 {
			t.Error("通報が dismissed になっていないか、reviewed_by・reviewed_at が記録されていません")
		}
		if n := h.count(`select count(*) from public.drops where id = $1::uuid and status = 'hidden'`, id); n != 1 {
			t.Error("寿命が尽きた Drop が表示に戻りました")
		}
		if got := dropExpiresAt(t, h, id); got != expiresAt {
			t.Errorf("寿命が尽きた Drop の寿命が変わりました（%s → %s）。寿命は延ばさない", expiresAt, got)
		}
	})
}

// dropExpiresAt は、Drop の寿命（expires_at）を文字列で返す（変わっていないかを比べる）。
func dropExpiresAt(t *testing.T, h *harness, dropID string) string {
	t.Helper()
	var v string
	if err := h.queryRow(`select expires_at::text from public.drops where id = $1::uuid`, dropID).Scan(&v); err != nil {
		t.Fatalf("Drop の寿命を読めません: %v", err)
	}
	return v
}
