package drop

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/chrom9103/air-drop/backend/internal/auth"
	"github.com/chrom9103/air-drop/backend/internal/location"
)

// 拾う・読む（API-04。docs/api/v1/drops.md、docs/db.md §4.2）。
//
// API-04-0 は骨組み（入出力の型、登録、仮のハンドラー）だけ。処理は次の子Issueで書く。
//   - API-04-1（#167）：catchDrop
//   - API-04-2（#168）：getDrop

// catchRequest は、POST /v1/drops/{id}/catch のリクエストボディ。型名は OpenAPI のスキーマ名（CatchRequest）になる。
type catchRequest struct {
	Position location.Position `json:"position" doc:"現在地（docs/api/README.md §3.1）"`
}

// catchInput・getInput の ID は、パスの Drop の ID。UUID でなければ、Huma の検証が 400 invalid_request にする
// （docs/api/README.md §5。形の誤りは、範囲外のパラメーターも含めて 400）。
// 共通の構造体に埋め込むと Huma が format を検証しないので、それぞれの型に書く（drop_test.go の TestInputValidation）。
type catchInput struct {
	ID   string `path:"id" format:"uuid" doc:"Drop の ID"`
	Body catchRequest
}

type getInput struct {
	ID string `path:"id" format:"uuid" doc:"Drop の ID"`
}

// dropView は、Drop の中身。型名は OpenAPI のスキーマ名（DropView）になる。
// 投稿者の ID、正確な位置、作成日時、O2 の回数は持たない（docs/api/v1/drops.md）。
type dropView struct {
	ID              string    `json:"id" format:"uuid" doc:"Drop の ID"`
	BodyText        *string   `json:"body_text" doc:"本文（140字以内）。ないときは null"`
	ImageURL        *string   `json:"image_url" doc:"画像の読み取り用の署名付き URL。ないときは null。秘密情報なので、ログに出さない"`
	AudioURL        *string   `json:"audio_url" doc:"音声の読み取り用の署名付き URL。ないときは null。秘密情報なので、ログに出さない"`
	AudioDurationMS *int32    `json:"audio_duration_ms" doc:"音声の長さ（ミリ秒）。ないときは null"`
	ExpiresAt       time.Time `json:"expires_at" doc:"寿命が尽きる時刻"`
	DisplayName     string    `json:"display_name" doc:"投稿時の表示名"`
	IsMine          bool      `json:"is_mine" doc:"自分の Drop か"`
}

type dropOutput struct {
	Body dropView
}

func (h *Handler) registerRead(api huma.API) {
	huma.Register(api, auth.Require(huma.Operation{
		OperationID: "catch-drop",
		Method:      http.MethodPost,
		Path:        "/v1/drops/{id}/catch",
		Summary:     "Drop を拾い、中身を返す",
		Description: "ガイドラインに同意してから使える（未同意なら 403 guidelines_required）。" +
			"位置の確認（誤差の上限、キャンパスの範囲、移動速度）を通らなければ 422 low_accuracy・out_of_campus・position_rejected、" +
			"Drop との距離が 25m ＋ 誤差より遠ければ 422 out_of_range。" +
			"寿命が尽きた・非表示・存在しない Drop は 404 not_found。すでに拾った Drop をもう一度拾っても、結果は変わらない。",
		Tags: []string{"drops"},
		// 422 は位置の失敗と out_of_range（入力の形の誤りは 400）
		Errors: []int{http.StatusNotFound, http.StatusUnprocessableEntity},
	}, auth.Agreed), h.catchDrop)

	huma.Register(api, auth.Require(huma.Operation{
		OperationID: "get-drop",
		Method:      http.MethodGet,
		Path:        "/v1/drops/{id}",
		Summary:     "拾った Drop か自分の Drop の中身を返す",
		Description: "ガイドラインに同意してから使える（未同意なら 403 guidelines_required）。" +
			"拾っていない他人の Drop、寿命が尽きた・非表示の Drop、存在しない Drop は 404 not_found（区別しない）。" +
			"署名付き URL の期限が切れたら、呼び直して新しい URL をもらう。",
		Tags:   []string{"drops"},
		Errors: []int{http.StatusNotFound},
	}, auth.Agreed), h.getDrop)
}

// catchDrop は、Drop を拾う（API-04-1、#167 で書く）。
//
// TODO(API-04-1)：docs/db.md §4.2 の流れで書く。
//   - 1つのトランザクションで、位置の確認（h.location.Verify、時刻は h.now()）→ Drop との距離（25m ＋ 誤差。正確な位置で測る）
//     → 拾った記録（catches）を書く。out_of_range で断ったときはロールバックし、位置の確認で記録した位置も取り消す
//   - 寿命が尽きた・非表示・存在しない Drop は 404 not_found
//   - レスポンスは getDrop と同じ dropView
func (h *Handler) catchDrop(_ context.Context, _ *catchInput) (*dropOutput, error) {
	return nil, huma.Error501NotImplemented("not implemented")
}

// getDrop は、Drop の中身を返す（API-04-2、#168 で書く）。
//
// TODO(API-04-2)：
//   - 拾った Drop か自分の Drop だけを返す。それ以外と、寿命が尽きた・非表示・存在しない Drop は 404 not_found
//   - 画像・音声は h.signer.SignReadMany で読み取り用の署名付き URL を発行して返す（Go を経由しない）
//   - is_mine は自分の Drop か。投稿者の ID は返さない
func (h *Handler) getDrop(_ context.Context, _ *getInput) (*dropOutput, error) {
	return nil, huma.Error501NotImplemented("not implemented")
}
