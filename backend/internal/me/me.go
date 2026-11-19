// Package me は、自分の状態の取得、ガイドラインへの同意、ニックネームの設定のエンドポイントを持つ（docs/api/v1/me.md）。
package me

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"github.com/chrom9103/air-drop/backend/internal/auth"
	"github.com/chrom9103/air-drop/backend/internal/jsonbody"
	"github.com/chrom9103/air-drop/backend/internal/problem"
	"github.com/chrom9103/air-drop/backend/internal/profile"
)

// NicknameMaxRunes は、ニックネームの文字数の上限（前後の空白を除く。コードポイントで数える）。
// profiles の check（1〜16字）に合わせる。フロント（frontend/src/lib/me/nickname.ts）と揃えて変える。
const NicknameMaxRunes = 16

// Handler は、/v1/me のエンドポイントを持つ。profiles の読み書きは profile.Store に任せる。
type Handler struct {
	profiles *profile.Store
	now      func() time.Time
}

// New は、profiles で profiles の行を読み書きする Handler を返す。
// OpenAPI の生成では DB を使わないので、profile.NewStore(nil) でもよい。
// profiles は、認証のミドルウェア（auth.Authorize）と同じものを渡す（server.New）。
func New(profiles *profile.Store) *Handler {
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
type meUpdate struct {
	Nickname string `json:"nickname" doc:"ニックネーム。前後の空白を除いて1〜16字。他の人と同じ名前も使える"`
}

// meUpdateInput は、PATCH /v1/me の入力。Huma の検証は、型の違う値や壊れた JSON を 422（code なし）にするので、
// ボディはそのまま受け取って自分で読み、どれも 400 invalid_request にする（docs/api/README.md §5）。
// OpenAPI のリクエストボディは、jsonbody.Register で meUpdate のスキーマを載せる。
type meUpdateInput struct {
	RawBody []byte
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

	jsonbody.Register[meUpdate](api, auth.Require(huma.Operation{
		OperationID: "update-me",
		Method:      http.MethodPatch,
		Path:        "/v1/me",
		Summary:     "ニックネームを設定・変更する",
		Description: "ガイドラインに同意してから使える（未同意なら 403 guidelines_required）。" +
			"前後の空白を除いて保存する。範囲外や読めないボディは 400 invalid_request。過去の Drop の表示名は変わらない。",
		Tags:   []string{"me"},
		Errors: []int{http.StatusBadRequest},
	}, auth.Agreed), h.updateMe)
}

func (h *Handler) getMe(ctx context.Context, _ *struct{}) (*meOutput, error) {
	p, ok := auth.ProfileFrom(ctx)
	if !ok {
		// 認証のミドルウェアを通っていれば入っている。
		return nil, huma.Error500InternalServerError("internal server error", errors.New("me: profile is not in context"))
	}
	return h.output(p), nil
}

func (h *Handler) agreeGuidelines(ctx context.Context, _ *struct{}) (*meOutput, error) {
	return h.updateProfile(ctx, h.profiles.AgreeGuidelines)
}

func (h *Handler) updateMe(ctx context.Context, in *meUpdateInput) (*meOutput, error) {
	raw, ok := decodeNickname(in.RawBody)
	if !ok {
		return nil, problem.New(problem.InvalidRequest, "request body must be a JSON object with nickname")
	}
	nickname, ok := normalizeNickname(raw)
	if !ok {
		// 入力値は返さない（docs/logging-and-errors.md）
		return nil, problem.New(problem.InvalidRequest, "nickname length is out of range")
	}
	return h.updateProfile(ctx, func(ctx context.Context, id uuid.UUID) (profile.Profile, error) {
		return h.profiles.UpdateNickname(ctx, id, nickname)
	})
}

// updateProfile は、自分の profiles の行を update で書き換え、書き換えた後の状態を返す。
// エラーは auth.ProfileError でレスポンスにする（利用者が消えていれば 401）。
func (h *Handler) updateProfile(
	ctx context.Context,
	update func(ctx context.Context, id uuid.UUID) (profile.Profile, error),
) (*meOutput, error) {
	cur, ok := auth.ProfileFrom(ctx)
	if !ok {
		// 認証のミドルウェアを通っていれば入っている。
		return nil, huma.Error500InternalServerError("internal server error", errors.New("me: profile is not in context"))
	}
	p, err := update(ctx, cur.ID)
	if err != nil {
		return nil, auth.ProfileError(err)
	}
	return h.output(p), nil
}

// decodeNickname は、PATCH /v1/me のボディ（meUpdate）から nickname の値を取り出す。
// ボディは、キーが nickname（大文字小文字も一致）の1つだけで、値が文字列の JSON オブジェクトに限る。
// encoding/json の Unmarshal は、キーの大文字小文字を区別せず、知らないキーや重なったキーを黙って受け付ける
// （{"Nickname": …} が通る、{"nick": …} が空文字になる、など）ので、トークンを順に読んで確かめる。
func decodeNickname(raw []byte) (string, bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return "", false
	}
	var nickname string
	found := false
	for dec.More() {
		key, err := dec.Token()
		if err != nil || key != "nickname" || found {
			return "", false
		}
		value, err := dec.Token()
		s, isString := value.(string)
		if err != nil || !isString {
			return "", false
		}
		nickname, found = s, true
	}
	if tok, err := dec.Token(); err != nil || tok != json.Delim('}') {
		return "", false
	}
	// オブジェクトの後ろに、ほかの値が続かない
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return "", false
	}
	return nickname, found
}

// normalizeNickname は、前後の空白を除き、文字数（コードポイント）が範囲内かを確かめる。
// 空白の範囲は、フロントの検査（JavaScript の String.prototype.trim）と揃える（isTrimSpace）。
// U+0000 を含むものも範囲外にする。PostgreSQL の text は U+0000 を保存できず、DB のエラー（500）になるため。
// フロントの検査（frontend/src/lib/me/nickname.ts）も同じく断る。
func normalizeNickname(raw string) (string, bool) {
	s := strings.TrimFunc(raw, isTrimSpace)
	n := utf8.RuneCountInString(s)
	return s, utf8.ValidString(s) && !strings.ContainsRune(s, 0) && n >= 1 && n <= NicknameMaxRunes
}

// isTrimSpace は、JavaScript の String.prototype.trim が除く文字（ECMAScript の WhiteSpace と LineTerminator）かを返す。
// unicode.IsSpace との違いは2つだけ：U+0085（NEL）は除かず、U+FEFF（BOM）は除く。
// フロントとサーバーで除く文字が違うと、フロントで通った名前がサーバーで 400 になる（またはその逆）ため。
func isTrimSpace(r rune) bool {
	switch r {
	case '\u0085':
		return false
	case '\uFEFF':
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
