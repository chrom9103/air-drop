package drop

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/chrom9103/air-drop/backend/internal/auth"
	"github.com/chrom9103/air-drop/backend/internal/location"
)

// O2 を送る（API-05。docs/api/v1/drops.md、docs/db.md §4.3）。SQL は backend/queries/drop_o2.sql に書く。
//
// API-05-0 で骨組み（入出力の型、登録）を作り、処理は子Issueで書く。
//   - API-05-1（#170）：sendO2（まだ 501 を返す）

// o2Request は、POST /v1/drops/{id}/o2 のリクエストボディ。型名は OpenAPI のスキーマ名（O2Request）になる。
type o2Request struct {
	Position location.Position `json:"position" doc:"現在地（docs/api/README.md §3.1）"`
}

// o2Input の ID は、パスの Drop の ID。UUID でなければ、Huma の検証が 400 invalid_request にする（read.go の catchInput と同じ）。
type o2Input struct {
	ID   string `path:"id" format:"uuid" doc:"Drop の ID"`
	Body o2Request
}

// o2Result は、O2 を送った結果。型名は OpenAPI のスキーマ名（O2Result）になる。
type o2Result struct {
	ExpiresAt time.Time `json:"expires_at" doc:"延びた後の寿命が尽きる時刻"`
	O2        o2Tank    `json:"o2" doc:"送った後の O2 のタンク"`
}

// o2Tank は、O2 のタンクの状態。型名は OpenAPI のスキーマ名（O2Tank）になる。
// GET /v1/me の o2（MeO2State、internal/me）と同じ形にする。
type o2Tank struct {
	Ready   bool       `json:"ready" doc:"満タンか（満タンのときだけ O2 を送れる）"`
	ReadyAt *time.Time `json:"ready_at" nullable:"true" doc:"タンクが満タンになる時刻。満タンなら null"`
}

type o2Output struct {
	Body o2Result
}

func (h *Handler) registerO2(api huma.API) {
	// 認可レベルは仕様では Active（投稿停止中でない）だが、Active は第2段階（F2）で効くもので、auth にはまだない。
	// 第2段階で auth.Active を足すときに、ここを auth.Agreed|auth.Active にする。
	huma.Register(api, auth.Require(huma.Operation{
		OperationID: "send-o2",
		Method:      http.MethodPost,
		Path:        "/v1/drops/{id}/o2",
		Summary:     "Drop に O2 を送り、寿命を延ばす",
		Description: "ガイドラインに同意してから使える（未同意なら 403 guidelines_required）。" +
			"寿命を 3 時間延ばす（残り 7 日を超えた分は切り捨てる）。自分の Drop にも送れる。" +
			"タンクが満タンでなければ 409 tank_not_full。" +
			"位置の確認（誤差の上限、キャンパスの範囲、移動速度）を通らなければ 422 low_accuracy・out_of_campus・position_rejected、" +
			"Drop との距離が 25m ＋ 誤差より遠ければ 422 out_of_range。" +
			"寿命が尽きた・非表示・存在しない Drop は 404 not_found。",
		Tags: []string{"drops"},
		// 422 は位置の失敗と out_of_range（入力の形の誤りは 400）
		Errors: []int{http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity},
	}, auth.Agreed), h.sendO2)
}

// sendO2 は、Drop に O2 を送る（API-05-1、#170 で書く）。
//
// TODO(API-05-1)：docs/db.md §4.3 の手順を、1つのトランザクション（database.InTx）で行う
//   - 位置の確認（h.location.Verify。誤差の上限、キャンパスの範囲、移動速度）。通らなければ、そのエラーを返す
//   - タンクが満タンか（行ロック）。満たなければ 409 tank_not_full
//   - 25m ＋ 誤差 以内の、表示中で寿命が残る Drop の寿命を +3 時間（残り 7 日で切り捨て）。
//     行がなければ 404 not_found、遠ければ 422 out_of_range（GetCatchableDrop と同じく区別する）
//   - タンクを空にし（o2_last_used_at）、o2_events に延びた秒数を記録する
//   - 自分の Drop にも送れる。拾っていない Drop に送れるかは未決（docs/api/v1/drops.md）
//   - 時刻は h.now() を Go から渡す。タンクの状態は profile.TankRefill から作る
func (h *Handler) sendO2(_ context.Context, _ *o2Input) (*o2Output, error) {
	return nil, huma.Error501NotImplemented("not implemented")
}
