// Package me は、自分の状態の取得、ガイドラインへの同意、ニックネームの設定のエンドポイントを持つ（docs/api/v1/me.md）。
package me

import (
	"context"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/chrom9103/air-drop/backend/internal/auth"
	"github.com/chrom9103/air-drop/backend/internal/problem"
	"github.com/chrom9103/air-drop/backend/internal/profile"
)

// NicknameMaxRunes は、ニックネームの文字数の上限（前後の空白を除く。コードポイントで数える）。
// profiles の check（1〜16字）と、フロント（frontend/src/lib/me/nickname.ts）と揃える。
const NicknameMaxRunes = 16

// Profiles は、/v1/me が使う profiles の書き換え。本番は profile.Store。
// 読むほうは、認証のミドルウェアが読んだ行（auth.CurrentProfile）を使う。
type Profiles interface {
	AgreeGuidelines(ctx context.Context, userID uuid.UUID) (profile.Profile, error)
	UpdateNickname(ctx context.Context, userID uuid.UUID, nickname string) (profile.Profile, error)
}

// Handler は、/v1/me のエンドポイントを持つ。
type Handler struct {
	profiles Profiles
	now      func() time.Time
}

// New は、profiles で profiles の行を書き換える Handler を返す。
func New(profiles Profiles) *Handler {
	return &Handler{profiles: profiles, now: time.Now}
}

// meState は、自分の状態（GET /v1/me と、同意・ニックネームの設定のレスポンス）。
// 型名は OpenAPI のスキーマ名（MeState）になる。
type meState struct {
	Role             string    `json:"role" enum:"user,admin" doc:"権限"`
	Nickname         *string   `json:"nickname" nullable:"true" doc:"ニックネーム。未設定なら null"`
	GuidelinesAgreed bool      `json:"guidelines_agreed" doc:"ガイドラインに同意したか"`
	Suspended        bool      `json:"suspended" doc:"投稿停止にされているか（第2段階）"`
	O2               meO2State `json:"o2" doc:"O2 のタンク"`
}

// meO2State は、O2 のタンクの状態。型名は OpenAPI のスキーマ名（MeO2State）になる。
type meO2State struct {
	Ready   bool       `json:"ready" doc:"満タンか（満タンのときだけ O2 を送れる）"`
	ReadyAt *time.Time `json:"ready_at" nullable:"true" doc:"タンクが満タンになる時刻。満タンなら null"`
}

type meOutput struct {
	Body meState
}

// meUpdate は、PATCH /v1/me のリクエストボディ。型名は OpenAPI のスキーマ名（MeUpdate）になる。
// 形の誤り（キーがない、型が違う、知らないキーなど）は、Huma の検証が 400 invalid_request にする（internal/problem）。
// 文字数は前後の空白を除いて数えるので、スキーマでは制限せず、ハンドラーで確かめる。
type meUpdate struct {
	Nickname string `json:"nickname" doc:"ニックネーム。前後の空白を除いて1〜16字。他の人と同じ名前も使える"`
}

type meUpdateInput struct {
	Body meUpdate
}

// Register は、/v1/me のエンドポイントを api に登録する。
func (h *Handler) Register(api huma.API) {
	huma.Register(api, auth.Require(huma.Operation{
		OperationID: "get-me",
		Method:      http.MethodGet,
		Path:        "/v1/me",
		Summary:     "自分の状態を取得する",
		Description: "ガイドラインに未同意でも使える。profiles に行がなければ作る（作成直後は満タン、ニックネームは未設定）。",
		Tags:        []string{"me"},
	}, auth.Authenticated), h.getMe)

	huma.Register(api, auth.Require(huma.Operation{
		OperationID: "agree-guidelines",
		Method:      http.MethodPost,
		Path:        "/v1/me/guidelines-agreement",
		Summary:     "ガイドラインに同意する",
		Description: "ガイドラインに未同意でも使える。すでに同意していれば、最初に同意した時刻のままにする。" +
			"レスポンスは仮で、GET /v1/me と同じ形を返す。",
		Tags: []string{"me"},
	}, auth.Authenticated), h.agreeGuidelines)

	huma.Register(api, auth.Require(huma.Operation{
		OperationID: "update-me",
		Method:      http.MethodPatch,
		Path:        "/v1/me",
		Summary:     "ニックネームを設定・変更する",
		Description: "ガイドラインに同意してから使える（未同意なら 403 guidelines_required）。" +
			"前後の空白を除いて保存する。範囲外や形の誤ったボディは 400 invalid_request。過去の Drop の表示名は変わらない。",
		Tags: []string{"me"},
	}, auth.Agreed), h.updateMe)
}

func (h *Handler) getMe(ctx context.Context, _ *struct{}) (*meOutput, error) {
	p, err := auth.CurrentProfile(ctx)
	if err != nil {
		return nil, err
	}
	return h.output(p), nil
}

func (h *Handler) agreeGuidelines(ctx context.Context, _ *struct{}) (*meOutput, error) {
	cur, err := auth.CurrentProfile(ctx)
	if err != nil {
		return nil, err
	}
	if cur.Agreed() {
		// すでに同意している。最初に同意した時刻のままなので、書き込まずに今の行を返す
		return h.output(cur), nil
	}
	p, err := h.profiles.AgreeGuidelines(ctx, cur.ID)
	if err != nil {
		return nil, auth.ProfileError(err)
	}
	return h.output(p), nil
}

func (h *Handler) updateMe(ctx context.Context, in *meUpdateInput) (*meOutput, error) {
	nickname, ok := NormalizeNickname(in.Body.Nickname)
	if !ok {
		// 入力値は返さない（docs/logging-and-errors.md）
		return nil, problem.New(problem.InvalidRequest, "nickname length is out of range")
	}
	cur, err := auth.CurrentProfile(ctx)
	if err != nil {
		return nil, err
	}
	p, err := h.profiles.UpdateNickname(ctx, cur.ID, nickname)
	if err != nil {
		return nil, auth.ProfileError(err)
	}
	return h.output(p), nil
}

// NormalizeNickname は、前後の空白を除き、文字数（コードポイント）が範囲内かを確かめる。
// 除く空白は、フロントの検査（JavaScript の String.prototype.trim）と揃える（IsTrimSpace）。
// U+0000 を含むものも範囲外にする。PostgreSQL の text は U+0000 を保存できず、DB のエラー（500）になるため。
// Drop のハンドルネーム（internal/drop、API-03）も同じ制限なので、これを使う。
func NormalizeNickname(raw string) (string, bool) {
	s := strings.TrimFunc(raw, IsTrimSpace)
	n := utf8.RuneCountInString(s)
	return s, !strings.ContainsRune(s, 0) && n >= 1 && n <= NicknameMaxRunes
}

// IsTrimSpace は、JavaScript の String.prototype.trim が除く文字（ECMAScript の WhiteSpace と LineTerminator）かを返す。
// unicode.IsSpace との違いは2つだけ：U+0085（NEL）は除かず、U+FEFF（BOM）は除く。
// フロントとサーバーで除く文字が違うと、フロントで通った名前がサーバーで 400 になる（またはその逆）ため。
func IsTrimSpace(r rune) bool {
	switch r {
	case 0x0085: // NEL
		return false
	case 0xFEFF: // BOM
		return true
	}
	return unicode.IsSpace(r)
}

func (h *Handler) output(p profile.Profile) *meOutput {
	return &meOutput{Body: state(p, h.now())}
}

// state は、profiles の行から自分の状態を作る。
func state(p profile.Profile, now time.Time) meState {
	s := meState{
		Role:             p.Role,
		Nickname:         p.Nickname,
		GuidelinesAgreed: p.Agreed(),
		Suspended:        p.SuspendedAt != nil,
		O2:               meO2State{Ready: true},
	}
	if fullAt, filling := p.TankFullAt(now); filling {
		fullAt = fullAt.UTC()
		s.O2 = meO2State{Ready: false, ReadyAt: &fullAt}
	}
	return s
}
