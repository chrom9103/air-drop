package admin

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chrom9103/air-drop/backend/internal/problem"
	"github.com/chrom9103/air-drop/backend/internal/storage"
	"github.com/chrom9103/air-drop/backend/internal/testutil"
)

// 通報の一覧（GET /v1/admin/reports）の統合テスト。開発用 Supabase のトランザクションの中で動かし、最後にロールバックする。
// DATABASE_URL がなければ、手元では飛ばす（testutil.NewTx）。
// 開発用 Supabase は共有なので、一覧には他の人の通報も入りうる。テストで作った通報の ID で引いて確かめる。

const reportsPath = "/v1/admin/reports"

// fakeSigner は、読み取り用の署名付き URL の偽物。頼まれたパスを記録し、パスを含む決まった URL を返す。
type fakeSigner struct {
	requested []string
	calls     int
	err       error
}

func (f *fakeSigner) SignReadMany(_ context.Context, paths []string) (map[string]storage.SignedURL, error) {
	f.calls++
	f.requested = append(f.requested, paths...)
	if f.err != nil {
		return nil, f.err
	}
	out := make(map[string]storage.SignedURL, len(paths))
	for _, p := range paths {
		out[p] = storage.SignedURL{URL: signedURLFor(p)}
	}
	return out, nil
}

// signedURLFor は、fakeSigner がパス path に返す URL。
func signedURLFor(path string) string { return "https://storage.test/sign/" + path }

// reportsFixture は、通報の一覧のテストの前提（トランザクション、投稿者、基準の時刻）。
type reportsFixture struct {
	t      *testing.T
	tx     pgx.Tx
	author pgtype.UUID
	// base は、通報された時刻の基準。共有の DB にある他の通報より新しくなるよう、未来にずらす。
	base time.Time
}

func newReportsFixture(t *testing.T) *reportsFixture {
	t.Helper()
	tx := testutil.NewTx(t)
	return &reportsFixture{t: t, tx: tx, author: testutil.CreateUser(t, tx), base: time.Now().Add(time.Hour).UTC().Truncate(time.Second)}
}

// drop は、f.author が置いた Drop を作る。
func (f *reportsFixture) drop(spec testutil.DropSpec) uuid.UUID {
	f.t.Helper()
	spec.Author = f.author
	return testutil.CreateDrop(f.t, f.tx, spec)
}

// report は、新しい利用者から Drop dropID への通報を、状態 status・通報された時刻 f.base + after で入れ、ID を返す。
func (f *reportsFixture) report(dropID uuid.UUID, status string, after time.Duration, detail *string) int64 {
	f.t.Helper()
	var id int64
	err := f.tx.QueryRow(context.Background(), `
		insert into public.reports (drop_id, reporter_id, reason, detail, status, created_at)
		values ($1, $2, 'spam', $3, $4, $5)
		returning id`, dropID, testutil.CreateUser(f.t, f.tx), detail, status, f.base.Add(after)).Scan(&id)
	if err != nil {
		f.t.Fatalf("insert reports: %v", err)
	}
	return id
}

// list は、管理者として一覧（query はクエリ文字列。"?status=open" など）を読む。
func (f *reportsFixture) list(signer *fakeSigner, query string) *httptest.ResponseRecorder {
	f.t.Helper()
	api := newTestAPIWith(f.t, f.tx, signer, nil)
	return testutil.Send(f.t, api, testutil.Request{Method: http.MethodGet, Path: reportsPath + query})
}

// reportItems は、一覧のレスポンスの items を、通報の ID ごとの項目と、並びどおりの ID にして返す。
// 投稿者の ID と正確な位置が含まれていないことも確かめる。
func reportItems(t *testing.T, rec *httptest.ResponseRecorder) (map[int64]map[string]any, []int64) {
	t.Helper()
	testutil.ExpectStatus(t, rec, http.StatusOK)
	for _, k := range []string{`"author_id"`, `"location"`} {
		if strings.Contains(rec.Body.String(), k) {
			t.Errorf("レスポンスに %s が含まれています", k)
		}
	}
	raw, ok := testutil.DecodeJSON(t, rec)["items"].([]any)
	if !ok {
		t.Fatalf("items が配列ではありません: %s", rec.Body.String())
	}
	m := map[int64]map[string]any{}
	var ids []int64
	for _, v := range raw {
		it, _ := v.(map[string]any)
		id, _ := it["id"].(float64)
		m[int64(id)] = it
		ids = append(ids, int64(id))
	}
	return m, ids
}

// only は、ids のうち want に含まれるものだけを、並びを保って返す（他の人の通報を除く）。
func only(ids, want []int64) []int64 {
	var out []int64
	for _, id := range ids {
		if slices.Contains(want, id) {
			out = append(out, id)
		}
	}
	return out
}

// status を省略したら、すべての状態の通報を、通報された時刻の新しい順に返す。
// status を渡したら、その状態の通報だけを返す。
func TestListReports_Status(t *testing.T) {
	f := newReportsFixture(t)
	d := f.drop(testutil.DropSpec{})
	open := f.report(d, "open", 1*time.Minute, nil)
	dismissed := f.report(d, "dismissed", 3*time.Minute, nil)
	actioned := f.report(f.drop(testutil.DropSpec{Hidden: true}), "actioned", 2*time.Minute, nil)
	all := []int64{open, dismissed, actioned}

	tests := []struct {
		query string
		want  []int64
	}{
		{"", []int64{dismissed, actioned, open}},
		{"?status=open", []int64{open}},
		{"?status=dismissed", []int64{dismissed}},
		{"?status=actioned", []int64{actioned}},
	}
	for _, tt := range tests {
		t.Run("query="+tt.query, func(t *testing.T) {
			_, ids := reportItems(t, f.list(&fakeSigner{}, tt.query))
			if got := only(ids, all); !slices.Equal(got, tt.want) {
				t.Errorf("ids = %v, want %v（通報された時刻の新しい順）", got, tt.want)
			}
		})
	}
}

// 項目は、通報（ID・理由・補足・時刻）と、通報された Drop（表示名・本文・状態・未対応の通報の数）を持つ。
// report_count は、その Drop への未対応（open）の通報だけを数える。対応済みの通報も、未対応の数を返す。
func TestListReports_Item(t *testing.T) {
	f := newReportsFixture(t)
	d := f.drop(testutil.DropSpec{})
	detail := "テストの補足"
	withDetail := f.report(d, "open", time.Minute, &detail)
	f.report(d, "open", 2*time.Minute, nil)
	dismissed := f.report(d, "dismissed", 3*time.Minute, nil)
	hiddenDrop := f.drop(testutil.DropSpec{Hidden: true})
	actioned := f.report(hiddenDrop, "actioned", 4*time.Minute, nil)

	items, _ := reportItems(t, f.list(&fakeSigner{}, ""))
	it := items[withDetail]
	if it == nil {
		t.Fatalf("一覧に通報 %d がありません", withDetail)
	}
	if it["reason"] != "spam" || it["detail"] != detail {
		t.Errorf("reason = %v, detail = %v", it["reason"], it["detail"])
	}
	if it["created_at"] != f.base.Add(time.Minute).Format(time.RFC3339) {
		t.Errorf("created_at = %v, want %s（UTC）", it["created_at"], f.base.Add(time.Minute).Format(time.RFC3339))
	}
	dr, _ := it["drop"].(map[string]any)
	want := map[string]any{
		"id": d.String(), "display_name": testutil.DropDisplayName, "body_text": testutil.DropBodyText,
		"image_url": nil, "audio_url": nil, "status": "active", "report_count": float64(2),
	}
	for k, v := range want {
		if dr[k] != v {
			t.Errorf("drop.%s = %v, want %v", k, dr[k], v)
		}
	}

	if got := items[dismissed]["detail"]; got != nil {
		t.Errorf("補足のない通報の detail = %v, want null", got)
	}
	if dr, _ := items[dismissed]["drop"].(map[string]any); dr["report_count"] != float64(2) {
		t.Errorf("対応済みの通報の drop.report_count = %v, want 2（Drop への未対応の通報の数）", dr["report_count"])
	}
	dr, _ = items[actioned]["drop"].(map[string]any)
	if dr["status"] != "hidden" || dr["report_count"] != float64(0) {
		t.Errorf("非表示の Drop：status = %v, report_count = %v, want hidden, 0", dr["status"], dr["report_count"])
	}
}

// 寿命が尽きて定期の削除を待っている Drop への通報も返す。
func TestListReports_ExpiredDrop(t *testing.T) {
	f := newReportsFixture(t)
	id := f.report(f.drop(testutil.DropSpec{ExpiresIn: -time.Minute}), "open", time.Minute, nil)
	items, _ := reportItems(t, f.list(&fakeSigner{}, "?status=open"))
	if _, ok := items[id]; !ok {
		t.Error("寿命が尽きた Drop への通報がありません")
	}
}

// 画像・音声があれば、読み取り用の署名付き URL を1回の要求でまとめて発行する。同じ Drop への通報が複数あっても、
// 同じパスは1回だけ頼む。
func TestListReports_Media(t *testing.T) {
	f := newReportsFixture(t)
	image := storage.NewObjectPath(f.author.Bytes, "webp")
	audio := storage.NewObjectPath(f.author.Bytes, "m4a")
	d := f.drop(testutil.DropSpec{ImagePath: image, AudioPath: audio, AudioDurationMS: 3000})
	r1 := f.report(d, "open", time.Minute, nil)
	r2 := f.report(d, "open", 2*time.Minute, nil)

	signer := &fakeSigner{}
	items, _ := reportItems(t, f.list(signer, "?status=open"))
	if signer.calls != 1 {
		t.Errorf("SignReadMany を %d 回呼びました, want 1", signer.calls)
	}
	for _, p := range []string{image, audio} {
		if n := countOf(signer.requested, p); n != 1 {
			t.Errorf("パスを %d 回頼みました, want 1", n)
		}
	}
	for _, id := range []int64{r1, r2} {
		dr, _ := items[id]["drop"].(map[string]any)
		if dr["image_url"] != signedURLFor(image) || dr["audio_url"] != signedURLFor(audio) {
			t.Errorf("通報 %d の drop の image_url・audio_url が、署名付き URL になっていません", id)
		}
	}
}

func countOf(s []string, v string) int {
	n := 0
	for _, x := range s {
		if x == v {
			n++
		}
	}
	return n
}

// 署名付き URL を発行できなければ 500 internal_error にする。Storage のエラーの文言は、レスポンスに出さない。
func TestListReports_SignError(t *testing.T) {
	f := newReportsFixture(t)
	d := f.drop(testutil.DropSpec{ImagePath: storage.NewObjectPath(f.author.Bytes, "webp")})
	f.report(d, "open", time.Minute, nil)

	testutil.CaptureProblemLogs(t)
	rec := f.list(&fakeSigner{err: errors.New("storage: secret detail")}, "?status=open")
	testutil.ExpectProblem(t, rec, problem.InternalError)
	if strings.Contains(rec.Body.String(), "secret detail") {
		t.Error("Storage のエラーの文言がレスポンスに出ています")
	}
}
