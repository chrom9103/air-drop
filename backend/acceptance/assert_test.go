//go:build acceptance

package acceptance

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chrom9103/air-drop/backend/internal/problem"
	"github.com/chrom9103/air-drop/backend/internal/testutil"
)

// expectStatus は、ステータスコードが want であることを確かめる。
func expectStatus(t *testing.T, r response, want int) {
	t.Helper()
	if r.Status != want {
		t.Fatalf("status = %d, want %d（本文: %s）", r.Status, want, problemSummary(r))
	}
}

// expect2xx は、成功（2xx）であることを確かめる。成功時のステータスコードが未定のエンドポイントで使う
// （docs/api/README.md §6）。
func expect2xx(t *testing.T, r response) {
	t.Helper()
	if r.Status < 200 || r.Status > 299 {
		t.Fatalf("status = %d, want 2xx（本文: %s）", r.Status, problemSummary(r))
	}
}

// expect4xx は、利用者の誤りとして断られた（4xx）ことを確かめる。code が未定のときに使う。
func expect4xx(t *testing.T, r response) {
	t.Helper()
	if r.Status < 400 || r.Status > 499 {
		t.Fatalf("status = %d, want 4xx（本文: %s）", r.Status, problemSummary(r))
	}
}

// expectProblem は、エラーが RFC 9457 の形式で、code とステータスが仕様どおりであることを確かめる
// （docs/api/README.md §3.2、§5）。入力値や検証メッセージを返す errors 配列がないことも確かめる。
func expectProblem(t *testing.T, r response, code problem.Code) {
	t.Helper()
	if r.Status != code.Status() {
		t.Fatalf("status = %d, want %d（code %q）（本文: %s）", r.Status, code.Status(), code, problemSummary(r))
	}
	if ct := r.Header.Get("Content-Type"); ct != "application/problem+json" {
		t.Errorf("Content-Type = %q, want application/problem+json", ct)
	}
	body := r.object(t)
	if got, _ := body["code"].(string); got != string(code) {
		t.Errorf("code = %q, want %q", got, code)
	}
	if got, _ := body["status"].(float64); int(got) != code.Status() {
		t.Errorf("body.status = %v, want %d", body["status"], code.Status())
	}
	if _, ok := body["errors"]; ok {
		t.Error("エラーレスポンスに errors 配列があります（docs/logging-and-errors.md §3.2）")
	}
}

// problemSummary は、失敗のメッセージに出すため、エラーレスポンスの code と status だけを返す。
// 本文全体は、個人情報や署名付き URL を含むかもしれないので出さない。
func problemSummary(r response) string {
	var p struct {
		Status int    `json:"status"`
		Code   string `json:"code"`
	}
	if err := json.Unmarshal(r.Body, &p); err != nil || p.Code == "" {
		return "（problem の形ではない）"
	}
	b, _ := json.Marshal(p)
	return string(b)
}

// leakedKeys は、どのレスポンスにも含めてはいけないキー（docs/api/README.md §3.2）。
var leakedKeys = []string{"author_id", "reporter_id", "user_id", "location", "accuracy_m"}

// assertNoLeak は、レスポンスに投稿者や通報した人の ID と正確な位置が含まれないことを確かめる。
// exact には、前提の Drop の正確な位置を渡す。その緯度と経度の組が、本文の 1 つのオブジェクト
// （{"lat": ..., "lng": ...} など）や配列（GeoJSON の [lng, lat] など）にそろって入っていないことを確かめる。
// 緯度か経度の片方だけでは判定しない。ぼかした位置は経度か緯度の片方が正確な位置と同じになりうるため。
func assertNoLeak(t *testing.T, r response, exact ...latLng) {
	t.Helper()
	var v any
	r.decode(t, &v)
	checkPosition := func(path string, value any) {
		for _, p := range exact {
			if holdsPosition(value, p) {
				t.Errorf("レスポンスに正確な位置があります（%s）", path)
			}
		}
	}
	checkPosition("（本文）", v)
	walkJSON(v, "", func(path string, key string, value any) {
		for _, k := range leakedKeys {
			if key == k {
				t.Errorf("レスポンスに %s があります（%s）", k, path)
			}
		}
		checkPosition(path, value)
	})
}

// holdsPosition は、オブジェクトか配列の直下の数値に、p の緯度と経度がそろって入っているかを返す。
func holdsPosition(v any, p latLng) bool {
	var values []any
	switch x := v.(type) {
	case map[string]any:
		for _, child := range x {
			values = append(values, child)
		}
	case []any:
		values = x
	default:
		return false
	}
	var hasLat, hasLng bool
	for _, child := range values {
		if f, ok := child.(float64); ok {
			hasLat = hasLat || f == p.Lat
			hasLng = hasLng || f == p.Lng
		}
	}
	return hasLat && hasLng
}

// walkJSON は、JSON の値をすべてたどり、各値について fn を呼ぶ。
func walkJSON(v any, path string, fn func(path, key string, value any)) {
	switch x := v.(type) {
	case map[string]any:
		for k, child := range x {
			p := path + "." + k
			fn(p, k, child)
			walkJSON(child, p, fn)
		}
	case []any:
		for _, child := range x {
			fn(path+"[]", "", child)
			walkJSON(child, path+"[]", fn)
		}
	}
}

// assertKeysAbsent は、オブジェクトに keys のどれも含まれないことを確かめる。
func assertKeysAbsent(t *testing.T, obj map[string]any, keys ...string) {
	t.Helper()
	for _, k := range keys {
		if _, ok := obj[k]; ok {
			t.Errorf("レスポンスに %s があります", k)
		}
	}
}

// assertKeysPresent は、オブジェクトに keys がすべて含まれることを確かめる（値が null でもよい）。
func assertKeysPresent(t *testing.T, obj map[string]any, keys ...string) {
	t.Helper()
	for _, k := range keys {
		if _, ok := obj[k]; !ok {
			t.Errorf("レスポンスに %s がありません", k)
		}
	}
}

// parseTime は、ISO 8601 の時刻を読む。
func parseTime(t *testing.T, v any) time.Time {
	t.Helper()
	s, ok := v.(string)
	if !ok {
		t.Fatalf("時刻が文字列ではありません: %v", v)
	}
	at, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatalf("時刻が ISO 8601 ではありません: %q", s)
	}
	if !strings.HasSuffix(s, "Z") {
		t.Errorf("時刻が UTC（Z）ではありません: %q", s)
	}
	return at
}

// assertNear は、時刻 got が want の前後 tolerance 以内であることを確かめる。
func assertNear(t *testing.T, name string, got, want time.Time, tolerance time.Duration) {
	t.Helper()
	if d := got.Sub(want); d < -tolerance || d > tolerance {
		t.Errorf("%s = %s, want %s（±%s）", name, got.UTC().Format(time.RFC3339), want.UTC().Format(time.RFC3339), tolerance)
	}
}

// endpoint は、認可のテストで呼ぶエンドポイント。
type endpoint struct {
	Method string
	Path   string
	Body   any
}

func (e endpoint) String() string { return e.Method + " " + e.Path }

// checkAuthRequired は、トークンがない・不正・期限切れ・別の鍵で署名した・発行元が違うとき、401 unauthorized になることを確かめる。
func checkAuthRequired(t *testing.T, h *harness, eps ...endpoint) {
	t.Helper()
	u := h.newUser(agreed())
	expired := h.claims(u.ID)
	expired.IssuedAt = time.Now().Add(-2 * time.Hour)
	expired.ExpiresAt = time.Now().Add(-time.Hour)
	expiredToken := "Bearer " + h.issuer.Token(t, expired)
	// 署名だけが違う（iss などは正しい）トークン。
	other := "Bearer " + testutil.NewIssuer(t).Token(t, h.claims(u.ID))
	// 署名は正しいが、発行元（iss）が SUPABASE_URL と違うトークン。
	wrongIssuer := "Bearer " + h.issuer.Token(t, h.issuer.DefaultClaims(u.ID))
	h.addSensitive(expiredToken, other, wrongIssuer)

	cases := []struct {
		name          string
		authorization string
	}{
		{"トークンがない", ""},
		{"Bearer ではない", "Basic dXNlcjpwYXNz"},
		{"JWT ではない", "Bearer not-a-jwt"},
		{"期限切れ", expiredToken},
		{"別の鍵で署名した", other},
		{"発行元が違う", wrongIssuer},
	}
	for _, ep := range eps {
		for _, c := range cases {
			t.Run(ep.String()+"/"+c.name, func(t *testing.T) {
				expectProblem(t, h.do(ep.Method, ep.Path, c.authorization, ep.Body), problem.Unauthorized)
			})
		}
	}
}

// checkGuidelinesRequired は、ガイドラインに未同意の利用者が 403 guidelines_required になることを確かめる。
func checkGuidelinesRequired(t *testing.T, h *harness, eps ...endpoint) {
	t.Helper()
	u := h.newUser(withNickname("受け入れテスト未同意"))
	for _, ep := range eps {
		t.Run(ep.String()+"/未同意", func(t *testing.T) {
			expectProblem(t, h.as(u, ep.Method, ep.Path, ep.Body), problem.GuidelinesRequired)
		})
	}
}

// checkAdminOnly は、管理者でない利用者が 403 forbidden になることを確かめる。
func checkAdminOnly(t *testing.T, h *harness, eps ...endpoint) {
	t.Helper()
	u := h.newUser(poster("受け入れテスト一般"))
	for _, ep := range eps {
		t.Run(ep.String()+"/管理者でない", func(t *testing.T) {
			expectProblem(t, h.as(u, ep.Method, ep.Path, ep.Body), problem.Forbidden)
		})
	}
}

// openAPIPath は、Huma が出力した OpenAPI（backend/openapi.json）。
var openAPIPath = filepath.Join("..", "openapi.json")

// openAPIOperations は、openapi.json に載っているパスとメソッドを返す。
func openAPIOperations(t *testing.T) map[string]map[string]bool {
	t.Helper()
	raw, err := os.ReadFile(openAPIPath)
	if err != nil {
		t.Fatalf("openapi.json を読めません: %v", err)
	}
	var doc struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("openapi.json の形が違います: %v", err)
	}
	ops := map[string]map[string]bool{}
	for p, methods := range doc.Paths {
		ops[p] = map[string]bool{}
		for m := range methods {
			ops[p][strings.ToUpper(m)] = true
		}
	}
	return ops
}

// checkInOpenAPI は、エンドポイントが openapi.json に載っていることを確かめる（フロントの型を生成するため）。
func checkInOpenAPI(t *testing.T, eps ...endpoint) {
	t.Helper()
	ops := openAPIOperations(t)
	for _, ep := range eps {
		if !ops[ep.Path][ep.Method] {
			t.Errorf("openapi.json に %s がありません（go -C backend run ./cmd/openapi で生成し直す）", ep)
		}
	}
}
