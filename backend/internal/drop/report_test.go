package drop

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/chrom9103/air-drop/backend/internal/problem"
	"github.com/chrom9103/air-drop/backend/internal/testutil"
)

// 通報（POST /v1/drops/{id}/reports）のテスト。統合テストは開発用 Supabase のトランザクションの中で動かし、最後にロールバックする。
// DATABASE_URL がなければ、手元では飛ばす（testutil.NewTx）。
// 理由の選択肢・補足の 500 字の上限は Huma の検証なので、受け入れテスト（TestAPI08_InvalidBody）が確かめる。

const testReportReason = "spam"

// reportDetail は、なし・空・空白だけを補足なし（NULL）にし、それ以外は送られたまま入れる。
func TestReportDetail(t *testing.T) {
	s := func(v string) *string { return &v }
	tests := []struct {
		name  string
		in    *string
		valid bool
		want  string
	}{
		{"なし", nil, false, ""},
		{"空", s(""), false, ""},
		{"半角の空白だけ", s("   "), false, ""},
		{"改行・全角の空白だけ", s("\n　\t"), false, ""},
		{"前後の空白は残す", s("  補足  "), true, "  補足  "},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := reportDetail(tt.in)
			if got.Valid != tt.valid || got.String != tt.want {
				t.Errorf("reportDetail = %+v, want valid=%v %q", got, tt.valid, tt.want)
			}
		})
	}
}

// report は、reporter として Drop を通報する。detail が nil なら補足を送らない。
func (f *catchesFixture) report(reporter uuid.UUID, id uuid.UUID, detail *string) *httptest.ResponseRecorder {
	f.t.Helper()
	body := map[string]any{"reason": testReportReason}
	if detail != nil {
		body["detail"] = *detail
	}
	api := newTestAPIWith(f.t, f.tx, &fakeSigner{}, func(h *Handler) { h.now = func() time.Time { return f.now } })
	return testutil.Send(f.t, api, testutil.Request{
		Method: http.MethodPost, Path: "/v1/drops/" + id.String() + "/reports", UserID: reporter, Body: testutil.JSON(f.t, body),
	})
}

func (f *catchesFixture) dropStatus(id uuid.UUID) string {
	f.t.Helper()
	var status string
	if err := f.tx.QueryRow(context.Background(), `select status from public.drops where id = $1`, id).Scan(&status); err != nil {
		f.t.Fatalf("select drops.status: %v", err)
	}
	return status
}

func (f *catchesFixture) dropHiddenAt(id uuid.UUID) *time.Time {
	f.t.Helper()
	var hiddenAt *time.Time
	if err := f.tx.QueryRow(context.Background(), `select hidden_at from public.drops where id = $1`, id).Scan(&hiddenAt); err != nil {
		f.t.Fatalf("select drops.hidden_at: %v", err)
	}
	return hiddenAt
}

// 拾った Drop を通報すると 204 で本文なし。送った理由と補足で、未対応（open）の行が入る。時刻は Go から渡す。
func TestReportDrop(t *testing.T) {
	f := newCatchesFixture(t)
	id := f.caughtDrop(testutil.DropSpec{})
	detail := "  補足  "

	rec := f.report(f.user, id, &detail)

	testutil.ExpectStatus(t, rec, http.StatusNoContent)
	if rec.Body.Len() != 0 {
		t.Errorf("body = %q, want 本文なし", rec.Body.String())
	}
	var reason, gotDetail, status string
	var createdAt time.Time
	if err := f.tx.QueryRow(context.Background(), `select reason, detail, status, created_at from public.reports
		where drop_id = $1 and reporter_id = $2`, id, f.user).Scan(&reason, &gotDetail, &status, &createdAt); err != nil {
		t.Fatalf("select reports: %v", err)
	}
	if reason != testReportReason || gotDetail != detail || status != "open" {
		t.Errorf("reports = (%q, %q, %q), want (%q, %q, open)", reason, gotDetail, status, testReportReason, detail)
	}
	// DB はマイクロ秒で持つので、丸めの差（1 マイクロ秒まで）は許す
	if d := createdAt.Sub(f.now); d < -time.Microsecond || d > time.Microsecond {
		t.Errorf("created_at = %v, want %v（Go から渡した時刻）", createdAt, f.now)
	}
	if f.dropStatus(id) != "active" {
		t.Error("通報 1 件で非表示になっています")
	}
}

// 補足が空白だけなら、補足なし（null）として受け付ける。
func TestReportDrop_BlankDetail(t *testing.T) {
	f := newCatchesFixture(t)
	id := f.caughtDrop(testutil.DropSpec{})
	blank := "   "

	testutil.ExpectStatus(t, f.report(f.user, id, &blank), http.StatusNoContent)
	if n := count(t, f.tx, `select count(*) from public.reports where drop_id = $1 and detail is null`, id); n != 1 {
		t.Error("空白だけの補足が、detail が null の行になっていません")
	}
}

// 同じ人の 2 回目の通報は 409 already_reported で、行は増えない。
func TestReportDrop_AlreadyReported(t *testing.T) {
	f := newCatchesFixture(t)
	id := f.caughtDrop(testutil.DropSpec{})
	testutil.ExpectStatus(t, f.report(f.user, id, nil), http.StatusNoContent)

	testutil.ExpectProblem(t, f.report(f.user, id, nil), problem.AlreadyReported)
	if n := count(t, f.tx, `select count(*) from public.reports where drop_id = $1`, id); n != 1 {
		t.Errorf("reports = %d, want 1", n)
	}
}

// 通報できない Drop は 404 not_found（区別しない）で、行は入らない。自分の Drop も通報できない。
func TestReportDrop_NotFound(t *testing.T) {
	tests := []struct {
		name string
		make func(f *catchesFixture) uuid.UUID
	}{
		{"拾っていない Drop", func(f *catchesFixture) uuid.UUID {
			return testutil.CreateDrop(f.t, f.tx, testutil.DropSpec{Author: testutil.CreateUser(f.t, f.tx)})
		}},
		{"存在しない Drop", func(*catchesFixture) uuid.UUID { return uuid.New() }},
		{"寿命が尽きた Drop", func(f *catchesFixture) uuid.UUID {
			return f.caughtDrop(testutil.DropSpec{ExpiresIn: -time.Minute})
		}},
		{"非表示の Drop", func(f *catchesFixture) uuid.UUID {
			return f.caughtDrop(testutil.DropSpec{Hidden: true})
		}},
		{"自分の Drop", func(f *catchesFixture) uuid.UUID {
			return uuid.MustParse(f.myDrop(testutil.DropSpec{}))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newCatchesFixture(t)
			id := tt.make(f)

			testutil.ExpectProblem(t, f.report(f.user, id, nil), problem.NotFound)
			if n := count(t, f.tx, `select count(*) from public.reports where reporter_id = $1`, f.user); n != 0 {
				t.Errorf("reports = %d, want 0", n)
			}
		})
	}
}

// 異なる利用者からの未対応の通報が 3 件に達したら、Drop を非表示にし（hidden_at も入る）、地図の光の粒も消える（トリガー）。
// 対応済み（dismissed）の通報は数えない。
func TestReportDrop_Hide(t *testing.T) {
	f := newCatchesFixture(t)
	id := f.caughtDrop(testutil.DropSpec{})
	reporters := []uuid.UUID{f.user}
	for range reportHideThreshold {
		u := testutil.CreateUser(t, f.tx).Bytes
		insertCatch(t, f.tx, u, id)
		reporters = append(reporters, u)
	}

	// 1 人目の通報は対応済みにして、数えないことを確かめる
	testutil.ExpectStatus(t, f.report(reporters[0], id, nil), http.StatusNoContent)
	if _, err := f.tx.Exec(context.Background(), `update public.reports set status = 'dismissed' where drop_id = $1`, id); err != nil {
		t.Fatalf("update reports: %v", err)
	}

	for i, u := range reporters[1:] {
		testutil.ExpectStatus(t, f.report(u, id, nil), http.StatusNoContent)
		hidden := i+1 >= reportHideThreshold
		want := "active"
		if hidden {
			want = "hidden"
		}
		if got := f.dropStatus(id); got != want {
			t.Fatalf("未対応の通報 %d 件で status = %s, want %s", i+1, got, want)
		}
		hiddenAt := f.dropHiddenAt(id)
		if !hidden {
			if hiddenAt != nil {
				t.Fatalf("未対応の通報 %d 件で hidden_at = %v, want nil", i+1, *hiddenAt)
			}
		} else {
			if hiddenAt == nil {
				t.Fatalf("未対応の通報 %d 件で hidden_at = nil, want %v", i+1, f.now)
			}
			// DB はマイクロ秒で持つので、丸めの差（1 マイクロ秒まで）は許す
			if d := hiddenAt.Sub(f.now); d < -time.Microsecond || d > time.Microsecond {
				t.Errorf("hidden_at = %v, want %v（Go から渡した時刻）", *hiddenAt, f.now)
			}
		}
	}
	if n := count(t, f.tx, `select count(*) from public.drop_markers where drop_id = $1`, id); n != 0 {
		t.Error("非表示にしたのに、地図の光の粒が残っています")
	}
}
