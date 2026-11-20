package server

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/chrom9103/air-drop/backend/internal/apiconfig"
	"github.com/chrom9103/air-drop/backend/internal/auth"
	"github.com/chrom9103/air-drop/backend/internal/logging"
	"github.com/chrom9103/air-drop/backend/internal/problem"
	"github.com/chrom9103/air-drop/backend/internal/profile"
	"github.com/chrom9103/air-drop/backend/internal/testutil"
)

// このファイルは、全エンドポイントに共通の決まりを、RegisterAll で登録したすべての操作に対してまとめて確かめる。
// 新しいエンドポイントを RegisterAll に登録すると、自動でここの対象になる。各ハンドラーのテストでは、同じことを書かない。
//
//   - OpenAPI：認証のある操作に 401・429・500 が、同意が要る操作に 403 が、入力（パラメーターかボディ）のある操作に 400 が載る。
//     422 は、op.Errors で自分で宣言した操作（位置の失敗を返すもの）にだけ載る。
//   - 認証のある操作は、トークンがなければ 401 unauthorized。同意が要る操作は、未同意なら 403 guidelines_required。
//     どちらも、ハンドラーと依存（profiles の書き換え、Storage など）を呼ぶ前に断る。

// endpoint は、OpenAPI に載った1つの操作。
type endpoint struct {
	method string
	path   string
	op     *huma.Operation
}

func (e endpoint) String() string { return e.method + " " + e.path }

// registeredEndpoints は、RegisterAll で登録したすべての操作を、パスとメソッドの順に返す。
func registeredEndpoints(t *testing.T) []endpoint {
	t.Helper()
	api := humachi.New(chi.NewRouter(), apiconfig.Config())
	RegisterAll(api, Deps{})
	paths := api.OpenAPI().Paths
	keys := make([]string, 0, len(paths))
	for p := range paths {
		keys = append(keys, p)
	}
	sort.Strings(keys)
	var eps []endpoint
	for _, p := range keys {
		item := paths[p]
		for _, m := range []struct {
			method string
			op     *huma.Operation
		}{
			{http.MethodGet, item.Get}, {http.MethodPost, item.Post}, {http.MethodPut, item.Put},
			{http.MethodPatch, item.Patch}, {http.MethodDelete, item.Delete},
		} {
			if m.op != nil {
				eps = append(eps, endpoint{method: m.method, path: p, op: m.op})
			}
		}
	}
	if len(eps) == 0 {
		t.Fatal("RegisterAll registered no operations")
	}
	return eps
}

// TestEndpoints_OpenAPIResponses は、各操作の OpenAPI に、返しうるエラーのステータスが載っていることを確かめる。
func TestEndpoints_OpenAPIResponses(t *testing.T) {
	for _, ep := range registeredEndpoints(t) {
		t.Run(ep.String(), func(t *testing.T) {
			has := func(status int) bool {
				_, ok := ep.op.Responses[strconv.Itoa(status)]
				return ok
			}
			var want []int
			if auth.RequiresAuth(ep.op) {
				want = append(want, http.StatusUnauthorized, http.StatusTooManyRequests, http.StatusInternalServerError)
				if auth.RequirementOf(ep.op) != auth.Authenticated {
					want = append(want, http.StatusForbidden)
				}
			}
			hasInput := len(ep.op.Parameters) > 0 || ep.op.RequestBody != nil
			if hasInput {
				want = append(want, http.StatusBadRequest)
			}
			for _, s := range want {
				if !has(s) {
					t.Errorf("responses has no %d", s)
				}
			}
			// 422 は、op.Errors で自分で宣言した操作にだけ残る。入力のある操作では、Huma が検証のエラーとして
			// op.Errors に 422 を1つ足すので、その分を除いて数える（problem.DocumentRequestErrors と同じ数え方）。
			declared := 0
			for _, s := range ep.op.Errors {
				if s == http.StatusUnprocessableEntity {
					declared++
				}
			}
			if hasInput {
				declared--
			}
			if has(http.StatusUnprocessableEntity) && declared <= 0 {
				t.Error("responses has 422, but the operation does not declare it in Errors (input errors are 400)")
			}
		})
	}
}

// unagreedProfiles は、認可のミドルウェアにはガイドライン未同意の行を返し、ハンドラーが使う書き換えが呼ばれたらテストを失敗にする。
type unagreedProfiles struct{ noProfiles }

func (unagreedProfiles) EnsureProfile(_ context.Context, id uuid.UUID) (profile.Profile, error) {
	p := testutil.NewProfile()
	p.ID = id
	return p, nil
}

// pathParam は、パスのパラメーター（{id} など）。
var pathParam = regexp.MustCompile(`\{[^}]+\}`)

// TestEndpoints_RejectBeforeHandler は、認証のある操作がトークンなしを 401 で、同意が要る操作が未同意を 403 で、
// ハンドラーと依存を呼ぶ前に断ることを、本番と同じ組み立て（New）で確かめる。
// 依存は、呼ばれたらテストを失敗にする偽物にする。ボディは付けない（認証・認可は、ボディを読む前に断る）。
func TestEndpoints_RejectBeforeHandler(t *testing.T) {
	verifier := auth.VerifierFunc(func(_ context.Context, token string) (uuid.UUID, error) {
		id, err := uuid.Parse(token)
		if err != nil {
			return uuid.Nil, auth.ErrInvalidToken
		}
		return id, nil
	})
	var checked int
	for _, ep := range registeredEndpoints(t) {
		if !auth.RequiresAuth(ep.op) {
			continue
		}
		checked++
		t.Run(ep.String(), func(t *testing.T) {
			h := New(logging.New(&bytes.Buffer{}, slog.LevelInfo), verifier,
				Deps{Profiles: unagreedProfiles{noProfiles{t}}, Storage: noUploads{t}},
				Options{RateLimitPerMinute: 1_000_000})
			path := pathParam.ReplaceAllString(ep.path, uuid.NewString())

			testutil.ExpectProblem(t, testutil.SendTo(t, h, testutil.Request{Method: ep.method, Path: path, NoAuth: true}), problem.Unauthorized)
			if auth.RequirementOf(ep.op) != auth.Authenticated {
				testutil.ExpectProblem(t, testutil.SendTo(t, h, testutil.Request{Method: ep.method, Path: path}), problem.GuidelinesRequired)
			}
		})
	}
	if checked == 0 {
		t.Fatal("no operation requires authentication")
	}
}

// TestEndpoints_InternalNotInOpenAPI は、内部 API（/internal/...）が OpenAPI に載らないことを確かめる。
// 内部 API は auth.RequireInternal で Hidden にする（docs/api/v1/internal.md）。
func TestEndpoints_InternalNotInOpenAPI(t *testing.T) {
	for _, ep := range registeredEndpoints(t) {
		if strings.HasPrefix(ep.path, auth.InternalPathPrefix) {
			t.Errorf("OpenAPI contains %s; register internal operations with auth.RequireInternal", ep)
		}
	}
}
