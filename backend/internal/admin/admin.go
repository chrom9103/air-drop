// Package admin は、管理者の操作（/v1/admin/...）のエンドポイントを持つ（docs/api/v1/admin.md）。
//
// どのエンドポイントも auth.Require(op, auth.Admin) で登録する。管理者（profiles.role が admin）でなければ
// 403 forbidden、ガイドラインに未同意なら 403 guidelines_required（BE-14）。
// 投稿者の ID（author_id）と正確な位置（location）は、管理者に返すレスポンスにも含めない。
//
// API-09-0 は骨組み（入出力の型、登録、仮のハンドラー）だけ。処理は子Issueで書き、SQL は backend/queries/admin.sql に書く。
//   - API-09-1（#179）：listReports
//   - API-09-2（#180）：resolveReport
//   - API-09-3（#181）：deleteDrop
package admin

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/chrom9103/air-drop/backend/internal/auth"
	"github.com/chrom9103/air-drop/backend/internal/database"
	"github.com/chrom9103/air-drop/backend/internal/drop"
)

// Handler は、/v1/admin のエンドポイントを持つ。
type Handler struct {
	// db は、エンドポイントのトランザクションを始めるのに使う（本番は *pgxpool.Pool、統合テストはトランザクション）。
	db database.DB
	// signer は、通報の一覧に出す画像・音声の読み取り用の署名付き URL を発行する（drop パッケージと同じ操作）。
	signer drop.ReadSigner
	// now は、今の時刻（対応した時刻 reviewed_at に使う）。テストでは差し替えられる。
	now func() time.Time
}

// New は、依存を持つ Handler を返す。
func New(db database.DB, signer drop.ReadSigner) *Handler {
	return &Handler{db: db, signer: signer, now: time.Now}
}

// Register は、このパッケージのエンドポイントを api に登録する。
func (h *Handler) Register(api huma.API) {
	h.registerListReports(api)
	h.registerResolveReport(api)
	h.registerDeleteDrop(api)
}

// ---- GET /v1/admin/reports（API-09-1） ----

// adminDrop は、通報の一覧に出す、通報された Drop。型名は OpenAPI のスキーマ名（AdminDrop）になる。
// 投稿者の ID と正確な位置は持たない。
type adminDrop struct {
	ID          string  `json:"id" format:"uuid" doc:"Drop の ID"`
	DisplayName string  `json:"display_name" doc:"投稿時の表示名"`
	BodyText    *string `json:"body_text" doc:"本文。ないときは null"`
	ImageURL    *string `json:"image_url" doc:"画像の読み取り用の署名付き URL。ないときは null。秘密情報なので、ログに出さない"`
	AudioURL    *string `json:"audio_url" doc:"音声の読み取り用の署名付き URL。ないときは null。秘密情報なので、ログに出さない"`
	Status      string  `json:"status" enum:"active,hidden" doc:"Drop の状態（active：表示中、hidden：非表示）"`
	ReportCount int32   `json:"report_count" doc:"この Drop への通報の数"`
}

// adminReportItem は、通報の一覧の項目。型名は OpenAPI のスキーマ名（AdminReportItem）になる。
// 理由の選択肢は DEC-07 の6種類（drop パッケージの reportRequest、DB の check 制約 reports_reason_valid と合わせる）。
type adminReportItem struct {
	ID        int64     `json:"id" doc:"通報の ID"`
	Reason    string    `json:"reason" enum:"targets_person,personal_info,inappropriate_content,copyright_violation,spam,other" doc:"通報の理由（DEC-07）"`
	Detail    *string   `json:"detail" doc:"通報の補足。ないときは null"`
	CreatedAt time.Time `json:"created_at" doc:"通報された時刻"`
	Drop      adminDrop `json:"drop" doc:"通報された Drop"`
}

type adminReportList struct {
	Items []adminReportItem `json:"items" nullable:"false" doc:"通報"`
}

type listReportsInput struct {
	Status string `query:"status" enum:"open,dismissed,actioned" doc:"通報の状態で絞る（open：未対応、dismissed：問題なし、actioned：非表示にした）"`
}

type listReportsOutput struct {
	Body adminReportList
}

func (h *Handler) registerListReports(api huma.API) {
	huma.Register(api, auth.Require(huma.Operation{
		OperationID: "list-reports",
		Method:      http.MethodGet,
		Path:        "/v1/admin/reports",
		Summary:     "通報の一覧",
		Description: "管理者だけが使える（管理者でなければ 403 forbidden）。" +
			"通報と、通報された Drop（投稿者の ID と正確な位置は含まない）を返す。status で通報の状態を絞れる。",
		Tags: []string{"admin"},
	}, auth.Admin), h.listReports)
}

// listReports は、通報の一覧を返す（API-09-1 で書く）。
//
// TODO(API-09-1)：
//   - status を省略したときの扱い（すべての状態を返すと推定）、並び順、件数の上限を決める
//   - report_count の数え方（その Drop への通報のすべてか、未対応だけか）を決める
//   - 画像・音声の署名付き URL は、DB のトランザクションの外でまとめて発行する（h.signer.SignReadMany。drop パッケージの view と同じ）
//   - 通報がなければ items は空の配列（null にしない）
func (h *Handler) listReports(_ context.Context, _ *listReportsInput) (*listReportsOutput, error) {
	return nil, huma.Error501NotImplemented("not implemented")
}

// ---- POST /v1/admin/reports/{id}/resolve（API-09-2） ----

// resolveReportRequest は、POST /v1/admin/reports/{id}/resolve のリクエストボディ。
// 型名は OpenAPI のスキーマ名（ResolveReportRequest）になる。
type resolveReportRequest struct {
	Action string `json:"action" enum:"hide,dismiss" doc:"対応（hide：Drop を非表示にする、dismiss：問題なし）"`
}

// resolveReportInput の ID は、パスの通報の ID（reports.id は bigint）。整数でなければ、Huma の検証が 400 invalid_request にする。
type resolveReportInput struct {
	ID   int64 `path:"id" doc:"通報の ID"`
	Body resolveReportRequest
}

func (h *Handler) registerResolveReport(api huma.API) {
	// 成功時のレスポンスは未定（docs/api/v1/admin.md）なので、仮で 204 No Content（本文なし）にする。
	// 存在しない通報は 404 not_found（推定。acceptance/provisional_test.go の presumedAdminMissingCode）。
	huma.Register(api, auth.Require(huma.Operation{
		OperationID:   "resolve-report",
		Method:        http.MethodPost,
		Path:          "/v1/admin/reports/{id}/resolve",
		DefaultStatus: http.StatusNoContent,
		Summary:       "通報に対応する",
		Description: "管理者だけが使える（管理者でなければ 403 forbidden）。" +
			"hide なら Drop を非表示にし、同じ Drop への未対応の通報をまとめて actioned にする。dismiss なら、その通報を問題なしにする。" +
			"対応した管理者と時刻を記録する。存在しない通報は 404 not_found。" +
			"成功時のレスポンスは未定で、仮で 204 No Content（本文なし）を返す。",
		Tags:   []string{"admin"},
		Errors: []int{http.StatusNotFound},
	}, auth.Admin), h.resolveReport)
}

// resolveReport は、通報に対応する（API-09-2 で書く）。
//
// TODO(API-09-2)：
//   - 管理者の利用者 ID を auth.UserID で取り出し、reviewed_by に入れる。reviewed_at は h.now() を Go から渡す
//   - hide：Drop を非表示（status = hidden、hidden_at）にし、同じ Drop への未対応の通報をまとめて actioned にする。
//     地図の光の粒は DB のトリガーが消す
//   - dismiss：その通報を dismissed にする。Drop は表示したまま
//   - 存在しない通報は 404 not_found（推定）
//   - 対応済みの通報にもう一度対応したとき、Drop がすでに非表示・削除済みのときの扱いを決める（仕様書に書かれていない）
func (h *Handler) resolveReport(_ context.Context, _ *resolveReportInput) (*struct{}, error) {
	return nil, huma.Error501NotImplemented("not implemented")
}

// ---- DELETE /v1/admin/drops/{id}（API-09-3） ----

// deleteDropInput の ID は、パスの Drop の ID。UUID でなければ、Huma の検証が 400 invalid_request にする。
type deleteDropInput struct {
	ID string `path:"id" format:"uuid" doc:"Drop の ID"`
}

func (h *Handler) registerDeleteDrop(api huma.API) {
	// 成功時のレスポンスは未定（docs/api/v1/admin.md）なので、仮で 204 No Content（本文なし）にする（DELETE /v1/drops/{id} と同じ）。
	// 存在しない Drop は 404 not_found（推定。acceptance/provisional_test.go の presumedAdminMissingCode）。
	huma.Register(api, auth.Require(huma.Operation{
		OperationID:   "delete-drop-as-admin",
		Method:        http.MethodDelete,
		Path:          "/v1/admin/drops/{id}",
		DefaultStatus: http.StatusNoContent,
		Summary:       "Drop を削除する（管理者）",
		Description: "管理者だけが使える（管理者でなければ 403 forbidden）。" +
			"通報がなくても Drop を削除する。存在しない Drop は 404 not_found。" +
			"成功時のレスポンスは未定で、仮で 204 No Content（本文なし）を返す。",
		Tags:   []string{"admin"},
		Errors: []int{http.StatusNotFound},
	}, auth.Admin), h.deleteDrop)
}

// deleteDrop は、管理者として Drop を削除する（API-09-3 で書く）。
//
// TODO(API-09-3)：
//   - drops の行を消す。拾った記録・O2・通報は連鎖で消え、画像・音声のパスは DB のトリガー
//     （drops_enqueue_cleanup、DB-09）が storage_cleanup に入れるので、ここで Storage を呼ばなくてよい
//   - 存在しない Drop は 404 not_found（推定）
func (h *Handler) deleteDrop(_ context.Context, _ *deleteDropInput) (*struct{}, error) {
	return nil, huma.Error501NotImplemented("not implemented")
}
