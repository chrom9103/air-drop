// Package me は、自分の状態の取得、ガイドラインへの同意、ニックネームの設定のエンドポイントを持つ（docs/api/v1/me.md）。
package me

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chrom9103/air-drop/backend/internal/auth"
	"github.com/chrom9103/air-drop/backend/internal/database"
	"github.com/chrom9103/air-drop/backend/internal/database/sqlcgen"
	"github.com/chrom9103/air-drop/backend/internal/problem"
)

// NicknameMaxRunes は、ニックネームの文字数の上限（前後の空白を除く。コードポイントで数える）。
// 仮の値。docs/api/v1/me.md・docs/db.md は「1〜20字（文字数は未決）」だが、profiles の check が 1〜16字のため、
// DB が受け付ける範囲に合わせている。決まったら、DB の check・フロント（frontend/src/lib/me/nickname.ts）と揃えて直す。
const NicknameMaxRunes = 16

// tankRefill は、O2 のタンクが空から満タンになるまでの時間（docs/db.md の profiles）。
const tankRefill = time.Hour

// Handler は、/v1/me のエンドポイントを持つ。
type Handler struct {
	db  sqlcgen.DBTX
	now func() time.Time
}

// New は、db（本番は接続プール、テストはトランザクション）を使う Handler を返す。
// OpenAPI の生成では DB を使わないので、nil でもよい。
func New(db sqlcgen.DBTX) *Handler {
	return &Handler{db: db, now: time.Now}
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
	Nickname string `json:"nickname" doc:"ニックネーム。前後の空白を除いて1〜16字（仮の値）。他の人と同じ名前も使える"`
}

// meUpdateInput は、PATCH /v1/me の入力。Huma の検証は、型の違う値や壊れた JSON を 422（code なし）にするので、
// ボディはそのまま受け取って自分で読み、どれも 400 invalid_request にする（docs/api/README.md §5）。
// OpenAPI のリクエストボディは、registerWithJSONBody で meUpdate のスキーマを載せる。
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

	registerWithJSONBody[meUpdate](api, auth.Require(huma.Operation{
		OperationID: "update-me",
		Method:      http.MethodPatch,
		Path:        "/v1/me",
		Summary:     "ニックネームを設定・変更する",
		Description: "前後の空白を除いて保存する。範囲外は 400 invalid_request。過去の Drop の表示名は変わらない。",
		Tags:        []string{"me"},
	}, auth.Agreed), h.updateMe)
}

// registerWithJSONBody は、ボディを RawBody で受けて自分で読むエンドポイントを登録し、
// OpenAPI には JSON（B のスキーマ）のリクエストボディを載せる。
// RawBody で受けると、Huma はリクエストボディを application/octet-stream として載せる。
// そのため、自分で作ったリクエストボディを渡し、登録した後で Huma が足した octet-stream を消す。
// ボディの検証は Huma に任せず、ハンドラーで行う（Huma の検証は code のない 422 を返すため）。
func registerWithJSONBody[B, I, O any](api huma.API, op huma.Operation, handler func(context.Context, *I) (*O, error)) {
	body := &huma.RequestBody{
		Required: true,
		Content: map[string]*huma.MediaType{
			"application/json": {Schema: api.OpenAPI().Components.Schemas.Schema(reflect.TypeFor[B](), true, "")},
		},
	}
	op.RequestBody = body
	op.SkipValidateBody = true
	huma.Register(api, op, handler)
	delete(body.Content, "application/octet-stream")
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
	return h.updateProfile(ctx, func(ctx context.Context, q *sqlcgen.Queries, id pgtype.UUID) (sqlcgen.Profile, error) {
		return q.AgreeGuidelines(ctx, id)
	})
}

func (h *Handler) updateMe(ctx context.Context, in *meUpdateInput) (*meOutput, error) {
	var body meUpdate
	if err := json.Unmarshal(in.RawBody, &body); err != nil {
		return nil, problem.New(problem.InvalidRequest, "request body must be a JSON object with nickname")
	}
	nickname, ok := normalizeNickname(body.Nickname)
	if !ok {
		// 入力値は返さない（docs/logging-and-errors.md）
		return nil, problem.New(problem.InvalidRequest, "nickname length is out of range")
	}
	return h.updateProfile(ctx, func(ctx context.Context, q *sqlcgen.Queries, id pgtype.UUID) (sqlcgen.Profile, error) {
		return q.UpdateNickname(ctx, sqlcgen.UpdateNicknameParams{
			ID:       id,
			Nickname: pgtype.Text{String: nickname, Valid: true},
		})
	})
}

// updateProfile は、自分の profiles の行を update で書き換え、書き換えた後の状態を返す。
// update には期限（database.WithQueryTimeout）を付けた ctx を渡すので、DB はその ctx で呼ぶ。
// DB のエラーは dbError でレスポンスにする。
func (h *Handler) updateProfile(
	ctx context.Context,
	update func(ctx context.Context, q *sqlcgen.Queries, id pgtype.UUID) (sqlcgen.Profile, error),
) (*meOutput, error) {
	id, err := userID(ctx)
	if err != nil {
		return nil, err
	}
	dbCtx, cancel := database.WithQueryTimeout(ctx)
	defer cancel()
	row, err := update(dbCtx, sqlcgen.New(h.db), id)
	if err != nil {
		return nil, dbError(err)
	}
	return h.output(auth.ProfileFromRow(row)), nil
}

// normalizeNickname は、前後の空白を除き、文字数（コードポイント）が範囲内かを確かめる。
// 空白の範囲は、フロントの検査（JavaScript の String.prototype.trim）と揃える（isTrimSpace）。
func normalizeNickname(raw string) (string, bool) {
	s := strings.TrimFunc(raw, isTrimSpace)
	n := utf8.RuneCountInString(s)
	return s, utf8.ValidString(s) && n >= 1 && n <= NicknameMaxRunes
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

func userID(ctx context.Context) (pgtype.UUID, error) {
	id, ok := auth.UserID(ctx)
	if !ok || id == uuid.Nil {
		return pgtype.UUID{}, huma.Error500InternalServerError("internal server error", errors.New("me: user id is not in context"))
	}
	return pgtype.UUID{Bytes: id, Valid: true}, nil
}

// dbError は、DB のエラーをレスポンスにする。行がない（認証の後に利用者が消えた）ときは 401 にする。
// どちらも DB のエラーの文言は返さない（5xx の原因は problem のロガーが型名だけ出す）。
func dbError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return huma.Error401Unauthorized("missing or invalid access token")
	}
	return huma.Error500InternalServerError("internal server error", err)
}

func (h *Handler) output(p auth.Profile) *meOutput {
	return &meOutput{Body: state(p, h.now())}
}

// state は、profiles の行から自分の状態を作る。
func state(p auth.Profile, now time.Time) meState {
	s := meState{
		Role:             p.Role,
		Nickname:         p.Nickname,
		GuidelinesAgreed: p.Agreed(),
		Suspended:        p.SuspendedAt != nil,
		O2:               meO2State{Ready: true},
	}
	if p.O2LastUsedAt != nil {
		if readyAt := p.O2LastUsedAt.Add(tankRefill); readyAt.After(now) {
			readyAt = readyAt.UTC()
			s.O2 = meO2State{Ready: false, ReadyAt: &readyAt}
		}
	}
	return s
}
