package admin

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chrom9103/air-drop/backend/internal/problem"
	"github.com/chrom9103/air-drop/backend/internal/testutil"
)

// 通報への対応（POST /v1/admin/reports/{id}/resolve）の統合テスト。開発用 Supabase のトランザクションの中で動かし、
// 最後にロールバックする。DATABASE_URL がなければ、手元では飛ばす（testutil.NewTx）。
// action の選択肢と必須、通報の ID の形は Huma の検証なので、admin_test.go の TestInputValidation が確かめる。
// 2人の管理者が同時に対応したときのロックの順番は、1つのトランザクションでは確かめられないので、ここでは書かない。

// resolveFixture は、対応のテストの前提。reportsFixture に、対応する管理者と、固定した今の時刻を足す。
type resolveFixture struct {
	*reportsFixture
	admin pgtype.UUID
	now   time.Time
}

func newResolveFixture(t *testing.T) *resolveFixture {
	t.Helper()
	f := newReportsFixture(t)
	// reviewed_by は profiles を参照するので、管理者の行も作る（役割は FixedProfile が admin にする）
	return &resolveFixture{reportsFixture: f, admin: testutil.CreateUser(t, f.tx), now: time.Now().UTC().Truncate(time.Second)}
}

// resolve は、f.admin として通報 reportID に action で対応する。
func (f *resolveFixture) resolve(reportID int64, action string) *httptest.ResponseRecorder {
	f.t.Helper()
	api := newTestAPIWith(f.t, f.tx, &fakeSigner{}, func(h *Handler) { h.now = func() time.Time { return f.now } })
	return testutil.Send(f.t, api, testutil.Request{
		Method: http.MethodPost,
		Path:   fmt.Sprintf("/v1/admin/reports/%d/resolve", reportID),
		Body:   testutil.JSON(f.t, map[string]string{"action": action}),
		UserID: f.admin.Bytes,
	})
}

// reportState は、通報の状態と、対応した管理者・時刻。
type reportState struct {
	status     string
	reviewedBy pgtype.UUID
	reviewedAt pgtype.Timestamptz
}

func (f *resolveFixture) reportState(id int64) reportState {
	f.t.Helper()
	var s reportState
	err := f.tx.QueryRow(context.Background(),
		`select status, reviewed_by, reviewed_at from public.reports where id = $1`, id).
		Scan(&s.status, &s.reviewedBy, &s.reviewedAt)
	if err != nil {
		f.t.Fatalf("select reports: %v", err)
	}
	return s
}

// expectReviewed は、通報 id が状態 status で、f.admin が f.now に対応した記録があることを確かめる。
func (f *resolveFixture) expectReviewed(id int64, status string) {
	f.t.Helper()
	s := f.reportState(id)
	if s.status != status {
		f.t.Errorf("通報 %d の status = %s, want %s", id, s.status, status)
	}
	if s.reviewedBy != f.admin {
		f.t.Errorf("通報 %d の reviewed_by が、対応した管理者ではありません", id)
	}
	if !s.reviewedAt.Valid || !s.reviewedAt.Time.Equal(f.now) {
		f.t.Errorf("通報 %d の reviewed_at = %v, want %v", id, s.reviewedAt.Time, f.now)
	}
}

// expectUnreviewed は、通報 id が状態 status のままで、対応の記録がないことを確かめる。
func (f *resolveFixture) expectUnreviewed(id int64, status string) {
	f.t.Helper()
	s := f.reportState(id)
	if s.status != status || s.reviewedBy.Valid || s.reviewedAt.Valid {
		f.t.Errorf("通報 %d = %+v, want status %s で対応の記録なし", id, s, status)
	}
}

// dropState は、Drop の状態・非表示にした時刻・寿命と、光の粒があるか。
type dropState struct {
	status    string
	hiddenAt  pgtype.Timestamptz
	expiresAt time.Time
	marker    bool
}

func (f *resolveFixture) dropState(id uuid.UUID) dropState {
	f.t.Helper()
	var s dropState
	err := f.tx.QueryRow(context.Background(), `
		select d.status, d.hidden_at, d.expires_at,
		       exists(select 1 from public.drop_markers m where m.drop_id = d.id)
		from public.drops d where d.id = $1`, id).Scan(&s.status, &s.hiddenAt, &s.expiresAt, &s.marker)
	if err != nil {
		f.t.Fatalf("select drops: %v", err)
	}
	return s
}

// setHiddenAt は、Drop の hidden_at を at にする（最初に非表示にした時刻が残るかを確かめるため）。
func (f *resolveFixture) setHiddenAt(id uuid.UUID, at time.Time) {
	f.t.Helper()
	if _, err := f.tx.Exec(context.Background(), `update public.drops set hidden_at = $2 where id = $1`, id, at); err != nil {
		f.t.Fatalf("update drops: %v", err)
	}
}

// hide は、Drop を非表示にし（hidden_at は今）、同じ Drop への未対応の通報をまとめて actioned にする。
// 対応済みの通報と、ほかの Drop への通報は変えない。
func TestResolveReport_Hide(t *testing.T) {
	f := newResolveFixture(t)
	d := f.drop(testutil.DropSpec{})
	r1 := f.report(d, "open", time.Minute, nil)
	r2 := f.report(d, "open", 2*time.Minute, nil)
	dismissed := f.report(d, "dismissed", 3*time.Minute, nil)
	other := f.report(f.drop(testutil.DropSpec{}), "open", 4*time.Minute, nil)

	testutil.ExpectStatus(t, f.resolve(r1, "hide"), http.StatusNoContent)

	s := f.dropState(d)
	if s.status != "hidden" || !s.hiddenAt.Valid || !s.hiddenAt.Time.Equal(f.now) {
		t.Errorf("Drop = %+v, want hidden で hidden_at が今", s)
	}
	if s.marker {
		t.Error("非表示にしたのに、光の粒が残っています")
	}
	f.expectReviewed(r1, "actioned")
	f.expectReviewed(r2, "actioned")
	f.expectUnreviewed(dismissed, "dismissed")
	f.expectUnreviewed(other, "open")
}

// すでに非表示の Drop でも hide を受け付け、hidden_at は最初の時刻のまま残す。
func TestResolveReport_HideAlreadyHidden(t *testing.T) {
	f := newResolveFixture(t)
	d := f.drop(testutil.DropSpec{Hidden: true})
	first := f.now.Add(-time.Hour)
	f.setHiddenAt(d, first)
	r := f.report(d, "open", time.Minute, nil)

	testutil.ExpectStatus(t, f.resolve(r, "hide"), http.StatusNoContent)

	if s := f.dropState(d); s.status != "hidden" || !s.hiddenAt.Time.Equal(first) {
		t.Errorf("Drop = %+v, want hidden で hidden_at は最初の時刻 %v のまま", s, first)
	}
	f.expectReviewed(r, "actioned")
}

// 表示中の Drop への dismiss は、その通報だけを dismissed にし、Drop は表示したまま。
func TestResolveReport_Dismiss(t *testing.T) {
	f := newResolveFixture(t)
	d := f.drop(testutil.DropSpec{})
	r1 := f.report(d, "open", time.Minute, nil)
	r2 := f.report(d, "open", 2*time.Minute, nil)

	testutil.ExpectStatus(t, f.resolve(r1, "dismiss"), http.StatusNoContent)

	f.expectReviewed(r1, "dismissed")
	f.expectUnreviewed(r2, "open")
	if s := f.dropState(d); s.status != "active" || s.hiddenAt.Valid || !s.marker {
		t.Errorf("Drop = %+v, want active のまま（光の粒もそのまま）", s)
	}
}

// 非表示の Drop への dismiss は、同じ Drop への未対応の通報もまとめて dismissed にし、
// 寿命が残っていれば表示に戻す（寿命は延ばさない。光の粒は DB のトリガーが作り直す）。
func TestResolveReport_DismissRestores(t *testing.T) {
	f := newResolveFixture(t)
	d := f.drop(testutil.DropSpec{Hidden: true})
	r1 := f.report(d, "open", time.Minute, nil)
	r2 := f.report(d, "open", 2*time.Minute, nil)
	other := f.report(f.drop(testutil.DropSpec{}), "open", 3*time.Minute, nil)
	before := f.dropState(d)

	testutil.ExpectStatus(t, f.resolve(r2, "dismiss"), http.StatusNoContent)

	f.expectReviewed(r1, "dismissed")
	f.expectReviewed(r2, "dismissed")
	f.expectUnreviewed(other, "open")
	s := f.dropState(d)
	if s.status != "active" || s.hiddenAt.Valid {
		t.Errorf("Drop = %+v, want active で hidden_at は null", s)
	}
	if !s.expiresAt.Equal(before.expiresAt) {
		t.Errorf("expires_at = %v, want %v（寿命は延ばさない）", s.expiresAt, before.expiresAt)
	}
	if !s.marker {
		t.Error("表示に戻したのに、光の粒がありません（DB-13 のトリガー）")
	}
}

// 寿命が尽きた非表示の Drop への dismiss は、通報をまとめて dismissed にするが、Drop は表示に戻さない。
func TestResolveReport_DismissExpired(t *testing.T) {
	f := newResolveFixture(t)
	d := f.drop(testutil.DropSpec{Hidden: true, ExpiresIn: -time.Minute})
	r1 := f.report(d, "open", time.Minute, nil)
	r2 := f.report(d, "open", 2*time.Minute, nil)

	testutil.ExpectStatus(t, f.resolve(r1, "dismiss"), http.StatusNoContent)

	f.expectReviewed(r1, "dismissed")
	f.expectReviewed(r2, "dismissed")
	if s := f.dropState(d); s.status != "hidden" || !s.hiddenAt.Valid || s.marker {
		t.Errorf("Drop = %+v, want hidden のまま（光の粒もなし）", s)
	}
}

// 対応済みの通報への resolve は 409 already_resolved で、通報も Drop も変えない。
func TestResolveReport_AlreadyResolved(t *testing.T) {
	for _, status := range []string{"dismissed", "actioned"} {
		for _, action := range []string{"hide", "dismiss"} {
			t.Run(status+"/"+action, func(t *testing.T) {
				f := newResolveFixture(t)
				d := f.drop(testutil.DropSpec{Hidden: status == "actioned"})
				r := f.report(d, status, time.Minute, nil)
				open := f.report(d, "open", 2*time.Minute, nil)
				before := f.dropState(d)

				testutil.ExpectProblem(t, f.resolve(r, action), problem.AlreadyResolved)

				f.expectUnreviewed(r, status)
				f.expectUnreviewed(open, "open")
				if s := f.dropState(d); s != before {
					t.Errorf("Drop = %+v, want %+v（変えない）", s, before)
				}
			})
		}
	}
}

// 存在しない通報は 404 not_found。
func TestResolveReport_NotFound(t *testing.T) {
	f := newResolveFixture(t)
	// 対照：存在する通報なら対応できる（ルートがないときも 404 になるため）
	testutil.ExpectStatus(t, f.resolve(f.report(f.drop(testutil.DropSpec{}), "open", time.Minute, nil), "dismiss"), http.StatusNoContent)
	testutil.ExpectProblem(t, f.resolve(9_000_000_000_000, "dismiss"), problem.NotFound)
}
