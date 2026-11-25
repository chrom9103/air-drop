package drop

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/chrom9103/air-drop/backend/internal/auth"
	"github.com/chrom9103/air-drop/backend/internal/location"
)

// Drop を置く（API-03。docs/api/v1/drops.md、docs/db.md §4.6）。SQL は backend/queries/drop_place.sql に書く。
//
// API-03-0 で骨組み（入出力の型、登録、ぼかしの依存）を作り、処理は子Issueで書く。
//   - API-03-1（#165）：placeDrop（まだ 501 を返す）

// placeRequest は、POST /v1/drops のリクエストボディ。型名は OpenAPI のスキーマ名（PlaceRequest）になる。
//
// position 以外は任意で、null も受け付ける（required:"false" と nullable:"true"）。
// タグで確かめるのは、形だけで決まるもの（本文の 140 字、音声の 15 秒）。前後の空白、ハンドルネームの文字数、
// 本文・画像・音声のどれかがあるか、音声の長さの有無、自分のフォルダのパスかは、ハンドラーで確かめる（placeDrop の TODO）。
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

// placeDrop は、Drop を置く（API-03-1、#165 で書く）。
//
// TODO(API-03-1)：docs/api/v1/drops.md の POST /v1/drops を、1つのトランザクション（database.InTx、期限は dbTimeout）で行う
//   - ボディを確かめる。形の誤りは 400 invalid_request（problem.InvalidRequest）
//   - 本文は前後の空白を除いて空でないこと（空白だけは断る）。本文・画像・音声のうち、少なくとも1つがあること
//   - audio_path があるなら audio_duration_ms も要る
//   - handle_name は、ニックネームと同じ確かめ方（前後の空白を除いて 1〜16 字、me.NicknameMaxRunes）
//   - image_path・audio_path は、自分のフォルダ（<自分の ID>/...）のパスであること。他人のフォルダなら 400（推定）
//   - 位置の確認（h.location.Verify。誤差の上限、キャンパスの範囲、移動速度）。通らなければ、そのエラーを返す
//   - 位置の確認を通った位置に h.blurrer.Blur を1回だけ呼び、結果を display_location に保存する
//     （Blur はキャンパスの中の位置だけを渡す前提なので、必ず位置の確認の後に呼ぶ）
//   - display_name は、handle_name があればそれ、なければ投稿時点のニックネーム（auth.CurrentProfile の行）
//   - location には送られてきた位置を保存する。寿命（expires_at）は h.now() から 24 時間（時刻は Go から渡す）
//   - 201 で id と expires_at を返す。投稿者の ID と正確な位置は返さない
func (h *Handler) placeDrop(_ context.Context, _ *placeInput) (*placeOutput, error) {
	return nil, huma.Error501NotImplemented("not implemented")
}
