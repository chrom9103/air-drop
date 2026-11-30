package server

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/chrom9103/air-drop/backend/internal/auth"
	"github.com/chrom9103/air-drop/backend/internal/logging"
	"github.com/chrom9103/air-drop/backend/internal/problem"
	"github.com/chrom9103/air-drop/backend/internal/profile"
	"github.com/chrom9103/air-drop/backend/internal/testutil"
)

// adminPathPrefix は、管理用 API のパスの接頭辞（docs/api/v1/admin.md）。
const adminPathPrefix = "/v1/admin/"

// agreedUserProfiles は、認可のミドルウェアにガイドラインに同意した一般の利用者の行を返し、
// ハンドラーが使う書き換えが呼ばれたらテストを失敗にする。
type agreedUserProfiles struct{ noProfiles }

func (agreedUserProfiles) EnsureProfile(_ context.Context, id uuid.UUID) (profile.Profile, error) {
	p := testutil.AgreedProfile()
	p.ID = id
	return p, nil
}

// TestEndpoints_AdminOnly は、管理用 API（/v1/admin/ の下）のすべての操作に管理者の条件が付いていて、
// 同意済みの一般の利用者を、ハンドラーと依存を呼ぶ前に 403 forbidden で断ることを確かめる（QA-03）。
// 管理用 API を足したときに auth.Admin を付け忘れると、ここで気づける。受け入れテスト（TestAPI09_Auth）と違い、CI で動く。
func TestEndpoints_AdminOnly(t *testing.T) {
	verifier := auth.VerifierFunc(func(_ context.Context, token string) (uuid.UUID, error) {
		id, err := uuid.Parse(token)
		if err != nil {
			return uuid.Nil, auth.ErrInvalidToken
		}
		return id, nil
	})
	var checked int
	for _, ep := range registeredEndpoints(t) {
		if !strings.HasPrefix(ep.path, adminPathPrefix) {
			continue
		}
		checked++
		t.Run(ep.String(), func(t *testing.T) {
			if auth.RequirementOf(ep.op)&auth.Admin == 0 {
				t.Fatal("管理者の条件（auth.Admin）が付いていません")
			}
			h := New(logging.New(&bytes.Buffer{}, slog.LevelInfo), verifier,
				Deps{Profiles: agreedUserProfiles{noProfiles{t}}, Storage: noUploads{t}},
				Options{RateLimitPerMinute: 1_000_000})
			// {id} は通報の整数と Drop の uuid があるが、認可は入力の検証より前に断るので、どちらでもよい。
			path := pathParam.ReplaceAllString(ep.path, uuid.NewString())
			testutil.ExpectProblem(t, testutil.SendTo(t, h, testutil.Request{Method: ep.method, Path: path}), problem.Forbidden)
		})
	}
	// 対照：管理用 API が 1 つも見つからなければ、何も確かめていない。
	if checked == 0 {
		t.Fatal("管理用 API（" + adminPathPrefix + "）が登録されていません")
	}
}
