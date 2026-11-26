package drop

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/chrom9103/air-drop/backend/internal/auth"
)

// 通報（API-08。docs/api/v1/drops.md の POST /v1/drops/{id}/reports）。SQL は backend/queries/reports.sql に書く。
//
// API-08-0 で骨組み（入出力の型、登録）を作り、処理は子Issueで書く。
//   - API-08-1（#177）：reportDrop（まだ 501 を返す）

// reportRequest は、POST /v1/drops/{id}/reports のリクエストボディ。型名は OpenAPI のスキーマ名（ReportRequest）になる。
// 理由の選択肢は DEC-07 で決めた6種類。DB の check 制約（reports_reason_valid）と、
// フロントの REPORT_REASONS（frontend/src/lib/guidelines/index.ts）と合わせる。
type reportRequest struct {
	Reason string `json:"reason" enum:"targets_person,personal_info,inappropriate_content,copyright_violation,spam,other" doc:"通報の理由（DEC-07）"`
	// Huma の maxLength は文字（rune）で数えるので、DB の char_length と同じ数え方になる。
	Detail *string `json:"detail,omitempty" maxLength:"500" doc:"任意の補足。500字以内"`
}

// reportInput の ID は、パスの Drop の ID。UUID でなければ、Huma の検証が 400 invalid_request にする（o2.go の o2Input と同じ）。
type reportInput struct {
	ID   string `path:"id" format:"uuid" doc:"Drop の ID"`
	Body reportRequest
}

func (h *Handler) registerReport(api huma.API) {
	// 認可レベルは仕様では Active（投稿停止中でない）だが、Active は第2段階（F2）で効くもので、auth にはまだない。
	// 第2段階で auth.Active を足すときに、ここを auth.Agreed|auth.Active にする（o2.go と同じ）。
	// 成功時のレスポンスは未定（docs/api/v1/drops.md）なので、仮で 204 No Content（本文なし）にする（DELETE /v1/drops/{id} と同じ）。
	huma.Register(api, auth.Require(huma.Operation{
		OperationID:   "report-drop",
		Method:        http.MethodPost,
		Path:          "/v1/drops/{id}/reports",
		DefaultStatus: http.StatusNoContent,
		Summary:       "Drop を通報する",
		Description: "ガイドラインに同意してから使える（未同意なら 403 guidelines_required）。" +
			"拾った Drop だけを通報できる。拾っていない・寿命が尽きた・非表示・存在しない Drop は 404 not_found（区別しない）。" +
			"同じ Drop をすでに通報していれば 409 already_reported。" +
			"異なる利用者からの未対応の通報が 3 件に達した Drop は、自動で非表示になる。" +
			"成功時のレスポンスは未定で、仮で 204 No Content（本文なし）を返す。",
		Tags:   []string{"drops"},
		Errors: []int{http.StatusNotFound, http.StatusConflict},
	}, auth.Agreed), h.reportDrop)
}

// reportDrop は、Drop を通報する（API-08-1、#177 で書く）。
//
// TODO(API-08-1)：1つのトランザクション（database.InTx、期限は dbTimeout）で行う
//   - 拾った（catches に行がある）、表示中で寿命が残る Drop か確かめる。なければ 404 not_found（problem.NotFound）。
//     拾っていない・存在しないを区別しない（docs/api/README.md §5。受け入れテストの presumedReportUnreachableCode）
//   - 自分の Drop を通報できるかは仕様書に書かれていない。決めた扱いを PR に書く
//   - reports に行を入れる（reason・detail。status は既定の open）。一意制約（reports_drop_id_reporter_id_key）に
//     当たったら 409 already_reported（problem.AlreadyReported）
//   - detail が空白だけのときは DB の check（btrim(detail) <> ''）で断られる。null として扱うか 400 にするかを決める
//   - 異なる利用者からの未対応（status = 'open'）の通報が 3 件（DEC-07。定数にする）に達したら、drops.status を 'hidden' にする。
//     同時に通報されても数え漏れないよう、drops の行をロックしてから数える
//   - 時刻は h.now() を Go から渡す
//   - 成功は 204 No Content（本文なし。仮）
func (h *Handler) reportDrop(_ context.Context, _ *reportInput) (*struct{}, error) {
	return nil, huma.Error501NotImplemented("not implemented")
}
