package drop

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chrom9103/air-drop/backend/internal/auth"
	"github.com/chrom9103/air-drop/backend/internal/database"
	"github.com/chrom9103/air-drop/backend/internal/database/sqlcgen"
	"github.com/chrom9103/air-drop/backend/internal/location"
	"github.com/chrom9103/air-drop/backend/internal/me"
	"github.com/chrom9103/air-drop/backend/internal/problem"
	"github.com/chrom9103/air-drop/backend/internal/storage"
)

// Drop を置く（API-03。docs/api/v1/drops.md、docs/db.md §4.6）。SQL は backend/queries/drop_place.sql に書く。
//
// API-03-0 で骨組み（入出力の型、登録、ぼかしの依存）を作り、処理は子Issueで書く。
//   - API-03-1（#165）：placeDrop（書いた）

// placeRequest は、POST /v1/drops のリクエストボディ。型名は OpenAPI のスキーマ名（PlaceRequest）になる。
//
// position 以外は任意で、null も受け付ける（required:"false" と nullable:"true"）。
// タグで確かめるのは、形だけで決まるもの（本文の 140 字、音声の 15 秒）。前後の空白、ハンドルネームの文字数、
// 本文・画像・音声のどれかがあるか、音声の長さの有無、自分のフォルダのパスかは、ハンドラーで確かめる（checkPlaceRequest）。
type placeRequest struct {
	Position        location.Position `json:"position" doc:"現在地（docs/api/README.md §3.1）"`
	HandleName      *string           `json:"handle_name" required:"false" nullable:"true" doc:"ハンドルネーム。ニックネームと同じ文字数の制限（前後の空白を除いて 1〜16 字）。なければ投稿時点のニックネームを表示名にする"`
	BodyText        *string           `json:"body_text" required:"false" nullable:"true" maxLength:"140" doc:"本文（140 字以内）。本文・画像・音声のうち、少なくとも1つは必須"`
	ImagePath       *string           `json:"image_path" required:"false" nullable:"true" doc:"POST /v1/uploads で受け取った、自分のフォルダの画像のパス"`
	AudioPath       *string           `json:"audio_path" required:"false" nullable:"true" doc:"POST /v1/uploads で受け取った、自分のフォルダの音声のパス"`
	AudioDurationMs *int32            `json:"audio_duration_ms" required:"false" nullable:"true" minimum:"1" maximum:"15000" doc:"音声の長さ（ミリ秒、1〜15000）。audio_path があるときは必須"`
}

type placeInput struct {
	Body placeRequest
}

// placeResult は、置いた Drop。型名は OpenAPI のスキーマ名（PlaceResult）になる。
type placeResult struct {
	ID        string    `json:"id" format:"uuid" doc:"置いた Drop の ID"`
	ExpiresAt time.Time `json:"expires_at" doc:"寿命が尽きる時刻（投稿時から 24 時間）"`
}

type placeOutput struct {
	Body placeResult
}

func (h *Handler) registerPlace(api huma.API) {
	// 認可レベルは仕様では Poster・Active だが、Active（投稿停止中でない）は第2段階（F2）で効くもので、auth にはまだない。
	// 第2段階で auth.Active を足すときに、ここを auth.Agreed|auth.Poster|auth.Active にする。
	huma.Register(api, auth.Require(huma.Operation{
		OperationID:   "place-drop",
		Method:        http.MethodPost,
		Path:          "/v1/drops",
		DefaultStatus: http.StatusCreated,
		Summary:       "Drop を置く",
		Description: "ガイドラインに同意し、ニックネームを設定してから使える（未同意なら 403 guidelines_required、" +
			"ニックネームが未設定なら 403 nickname_required）。" +
			"本文・画像・音声のうち、少なくとも1つは必須。画像・音声は POST /v1/uploads で受け取った、自分のフォルダのパスを送る。" +
			"位置の確認（誤差の上限、キャンパスの範囲、移動速度）を通らなければ 422 low_accuracy・out_of_campus・position_rejected。" +
			"ハンドルネームがあればそれを、なければ投稿時点のニックネームを表示名にする。寿命は投稿時から 24 時間。",
		Tags: []string{"drops"},
		// 422 は位置の失敗（入力の形の誤りは 400）
		Errors: []int{http.StatusUnprocessableEntity},
	}, auth.Agreed|auth.Poster), h.placeDrop)
}

// dropLifetime は、Drop の寿命（投稿時から 24 時間。docs/api/v1/drops.md）。
const dropLifetime = 24 * time.Hour

// エラーの文言。入力の値（本文・ハンドルネーム・パス）は含めない（docs/logging-and-errors.md）。
const (
	msgNoContent         = "body_text, image_path or audio_path is required"
	msgBlankBodyText     = "body_text must not be blank"
	msgAudioDurationNeed = "audio_duration_ms is required with audio_path"
	msgHandleNameInvalid = "handle_name length is out of range"
	msgImagePathNotOwned = "image_path is not in your folder"
	msgAudioPathNotOwned = "audio_path is not in your folder"
)

// placeContent は、確かめた後のリクエストの中身。DB に入れる値そのもの。
type placeContent struct {
	// handleName は、前後の空白を除いたハンドルネーム。なければ nil。
	handleName *string
	// bodyText は、送られてきたままの本文（前後の空白も残す）。なければ nil。
	bodyText        *string
	imagePath       *string
	audioPath       *string
	audioDurationMS *int32
}

// placeDrop は、Drop を置く（API-03-1。docs/api/v1/drops.md の POST /v1/drops、docs/db.md §4.6）。
//
//   - ボディを確かめてから（形の誤りは 400 invalid_request）、位置の確認から Drop の作成までを、
//     1つのトランザクション（database.InTx、期限は dbTimeout）で行う（place）
//   - 位置の確認を通らなければ、そのエラー（422）を返す。断ったら、位置の記録も取り消す
//   - 201 で id と expires_at を返す。投稿者の ID と正確な位置は返さない
func (h *Handler) placeDrop(ctx context.Context, in *placeInput) (*placeOutput, error) {
	userID, ok := auth.UserID(ctx)
	if !ok {
		// Require を付けているので、ここには来ない（ミドルウェアの付け忘れ）
		return nil, problem.OrInternal(errors.New("drop: user id is not in context"))
	}
	content, err := checkPlaceRequest(in.Body, userID)
	if err != nil {
		return nil, err
	}
	displayName, err := h.displayName(ctx, content.handleName)
	if err != nil {
		return nil, err
	}

	var res placeResult
	err = database.InTx(ctx, h.db, dbTimeout, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		res, err = h.place(ctx, tx, userID, in.Body.Position, displayName, content)
		return err
	})
	if err != nil {
		// 断ったとき（位置の確認）は problem のエラーなのでそのまま、DB の失敗は 500 にする
		return nil, problem.OrInternal(err)
	}
	return &placeOutput{Body: res}, nil
}

// checkPlaceRequest は、タグで確かめられないボディのルールを確かめる。誤りは 400 invalid_request の problem のエラーにする。
//
//   - 本文は、前後の空白を除いて空でないこと（空白だけは断る）。保存するのは送られてきたままの本文
//   - 本文・画像・音声のうち、少なくとも1つがあること
//   - audio_path があるなら audio_duration_ms も要る。audio_path がないのに長さだけあれば、長さは捨てる
//   - handle_name は、ニックネームと同じ確かめ方（前後の空白を除いて 1〜16 字。me.NormalizeNickname）
//   - image_path・audio_path は、自分のフォルダ（<自分の ID>/<uuid>.<拡張子>）のパスであること（storage.IsOwnedBy）。
//     他人のフォルダは 400（仕様書は「自分のフォルダのパス」とだけ書いているので、形の誤りとして扱う。推定）
func checkPlaceRequest(b placeRequest, userID uuid.UUID) (placeContent, error) {
	var c placeContent

	if b.BodyText != nil {
		// U+0000 は PostgreSQL の text に保存できない（DB のエラーで 500 になる）ので、ここで断る
		if strings.TrimFunc(*b.BodyText, me.IsTrimSpace) == "" || strings.ContainsRune(*b.BodyText, 0) {
			return c, problem.New(problem.InvalidRequest, msgBlankBodyText)
		}
		c.bodyText = b.BodyText
	}
	if b.ImagePath != nil {
		if !storage.IsOwnedBy(*b.ImagePath, userID) {
			return c, problem.New(problem.InvalidRequest, msgImagePathNotOwned)
		}
		c.imagePath = b.ImagePath
	}
	if b.AudioPath != nil {
		if !storage.IsOwnedBy(*b.AudioPath, userID) {
			return c, problem.New(problem.InvalidRequest, msgAudioPathNotOwned)
		}
		if b.AudioDurationMs == nil {
			return c, problem.New(problem.InvalidRequest, msgAudioDurationNeed)
		}
		c.audioPath = b.AudioPath
		c.audioDurationMS = b.AudioDurationMs
	}
	if c.bodyText == nil && c.imagePath == nil && c.audioPath == nil {
		return c, problem.New(problem.InvalidRequest, msgNoContent)
	}
	if b.HandleName != nil {
		name, ok := me.NormalizeNickname(*b.HandleName)
		if !ok {
			return c, problem.New(problem.InvalidRequest, msgHandleNameInvalid)
		}
		c.handleName = &name
	}
	return c, nil
}

// displayName は、Drop に保存する表示名を返す。ハンドルネームがあればそれ、なければ投稿時点のニックネーム
// （auth.CurrentProfile の行。auth.Poster を付けているので、必ず設定されている）。
func (h *Handler) displayName(ctx context.Context, handleName *string) (string, error) {
	if handleName != nil {
		return *handleName, nil
	}
	p, err := auth.CurrentProfile(ctx)
	if err != nil {
		return "", err
	}
	if p.Nickname == nil {
		// auth.Poster が 403 nickname_required にしているので、ここには来ない（条件の付け忘れ）
		return "", problem.OrInternal(errors.New("drop: nickname is not set"))
	}
	return *p.Nickname, nil
}

// place は、トランザクション tx の中で、位置の確認から Drop の作成までを行う（docs/db.md §4.1・§4.6）。
//
// エラーを返すと、呼ぶ側（database.InTx）がロールバックする。位置の確認で記録した位置（user_last_positions）も取り消す。
func (h *Handler) place(ctx context.Context, tx pgx.Tx, userID uuid.UUID, pos location.Position, displayName string, c placeContent) (placeResult, error) {
	now := h.now()

	// 誤差の上限、キャンパスの範囲、移動速度（docs/db.md §4.1）。通ったら位置を記録する
	if err := h.location.Verify(ctx, tx, database.UUID(userID), pos, now); err != nil {
		return placeResult{}, err
	}

	// Blur はキャンパスの中の位置だけを渡す前提なので、必ず位置の確認の後に、投稿ごとに1回だけ呼ぶ（docs/db.md §4.6）
	displayLat, displayLng := h.blurrer.Blur(pos.Lat, pos.Lng)

	row, err := sqlcgen.New(tx).InsertDrop(ctx, sqlcgen.InsertDropParams{
		AuthorID:        database.UUID(userID),
		DisplayName:     displayName,
		Lng:             pos.Lng,
		Lat:             pos.Lat,
		DisplayLng:      displayLng,
		DisplayLat:      displayLat,
		BodyText:        text(c.bodyText),
		ImagePath:       text(c.imagePath),
		AudioPath:       text(c.audioPath),
		AudioDurationMs: int4(c.audioDurationMS),
		ExpiresAt:       pgtype.Timestamptz{Time: now.Add(dropLifetime), Valid: true},
	})
	if err != nil {
		return placeResult{}, err
	}
	// 時刻は UTC で返す（docs/api/README.md §3.2）。pgx はローカルの時刻帯で読むので、ここで直す
	return placeResult{ID: uuid.UUID(row.ID.Bytes).String(), ExpiresAt: row.ExpiresAt.Time.UTC()}, nil
}

// text は、*string を pgtype.Text にする（nil は NULL）。
func text(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *s, Valid: true}
}

// int4 は、*int32 を pgtype.Int4 にする（nil は NULL）。
func int4(n *int32) pgtype.Int4 {
	if n == nil {
		return pgtype.Int4{}
	}
	return pgtype.Int4{Int32: *n, Valid: true}
}
