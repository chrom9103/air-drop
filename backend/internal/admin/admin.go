// Package admin は、管理者の操作（/v1/admin/...）のエンドポイントを持つ（docs/api/v1/admin.md）。
//
// どのエンドポイントも auth.Require(op, auth.Admin) で登録する。管理者（profiles.role が admin）でなければ
// 403 forbidden、ガイドラインに未同意なら 403 guidelines_required（BE-14）。
// 投稿者の ID（author_id）と正確な位置（location）は、管理者に返すレスポンスにも含めない。
//
// API-09-0 で骨組み（入出力の型、登録、仮のハンドラー）を作り、処理は子Issueで書く。SQL は backend/queries/admin.sql に書く。
//   - API-09-2（#180）：resolveReport
//   - API-09-3（#181）：deleteDrop
package admin

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chrom9103/air-drop/backend/internal/auth"
	"github.com/chrom9103/air-drop/backend/internal/database"
	"github.com/chrom9103/air-drop/backend/internal/database/sqlcgen"
	"github.com/chrom9103/air-drop/backend/internal/drop"
	"github.com/chrom9103/air-drop/backend/internal/problem"
	"github.com/chrom9103/air-drop/backend/internal/storage"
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

// dbTimeout は、1つのリクエストで DB（トランザクション全体）を待つ上限。drop パッケージと同じ値にする。
const dbTimeout = 5 * time.Second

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
	ReportCount int32   `json:"report_count" doc:"この Drop への未対応（open）の通報の数"`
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
	Items []adminReportItem `json:"items" nullable:"false" doc:"通報。通報された時刻の新しい順"`
}

type listReportsInput struct {
	Status string `query:"status" enum:"open,dismissed,actioned" doc:"通報の状態で絞る（open：未対応、dismissed：問題なし、actioned：非表示にした）。省略したら、すべての状態を返す"`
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
			"通報と、通報された Drop（投稿者の ID と正確な位置は含まない）を、通報された時刻の新しい順に返す。" +
			"status で通報の状態を絞れる（省略したらすべて）。件数の上限はない。report_count は、その Drop への未対応の通報の数。",
		Tags: []string{"admin"},
	}, auth.Admin), h.listReports)
}

// listReports は、通報の一覧を返す（docs/api/v1/admin.md）。
//
//   - status を省略したら、すべての状態を返す。並びは通報された時刻の新しい順。件数の上限は設けない
//   - report_count は、その Drop への未対応（open）の通報の数（自動で非表示にするしきい値と同じ数え方）
//   - 読むだけなので、トランザクションは張らない。画像・音声の署名付き URL は、DB を読んだ後で1回の要求でまとめて発行する
//   - 通報がなければ items は空の配列（null にしない）
func (h *Handler) listReports(ctx context.Context, in *listReportsInput) (*listReportsOutput, error) {
	rows, err := h.reportRows(ctx, in.Status)
	if err != nil {
		return nil, problem.OrInternal(err)
	}
	var urls map[string]storage.SignedURL
	if paths := mediaPaths(rows); len(paths) > 0 {
		// 1つでも発行できなければ（ファイルがないなど）一覧ごと 500 にする（drop パッケージの view と同じ）。
		// Storage の失敗は URL・パスを含まない
		if urls, err = h.signer.SignReadMany(ctx, paths); err != nil {
			return nil, problem.OrInternal(err)
		}
	}
	items := make([]adminReportItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, reportItem(row, urls))
	}
	return &listReportsOutput{Body: adminReportList{Items: items}}, nil
}

// reportRows は、通報の一覧の行を読む。status が空なら、すべての状態を読む。
func (h *Handler) reportRows(ctx context.Context, status string) ([]sqlcgen.ListReportsRow, error) {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	return sqlcgen.New(h.db).ListReports(ctx, pgtype.Text{String: status, Valid: status != ""})
}

// mediaPaths は、一覧の行の画像・音声のパスを、重ねずに返す。同じ Drop への通報が複数あっても、1回だけ署名する。
func mediaPaths(rows []sqlcgen.ListReportsRow) []string {
	seen := map[string]bool{}
	var paths []string
	for _, row := range rows {
		for _, p := range []pgtype.Text{row.ImagePath, row.AudioPath} {
			if p.Valid && !seen[p.String] {
				seen[p.String] = true
				paths = append(paths, p.String)
			}
		}
	}
	return paths
}

// reportItem は、一覧の行と署名付き URL から項目を作る。
func reportItem(row sqlcgen.ListReportsRow, urls map[string]storage.SignedURL) adminReportItem {
	return adminReportItem{
		ID:     row.ID,
		Reason: row.Reason,
		Detail: textPtr(row.Detail),
		// 時刻は UTC で返す（docs/api/README.md §3.2）。pgx はローカルの時刻帯で読むので、ここで直す
		CreatedAt: row.CreatedAt.Time.UTC(),
		Drop: adminDrop{
			ID:          uuid.UUID(row.DropID.Bytes).String(),
			DisplayName: row.DisplayName,
			BodyText:    textPtr(row.BodyText),
			ImageURL:    signedURLPtr(urls, row.ImagePath),
			AudioURL:    signedURLPtr(urls, row.AudioPath),
			Status:      row.DropStatus,
			ReportCount: row.ReportCount,
		},
	}
}

// textPtr は、NULL なら nil を返す（JSON では null になる）。
func textPtr(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	return &t.String
}

// signedURLPtr は、パスがあればその署名付き URL を、なければ nil を返す。
func signedURLPtr(urls map[string]storage.SignedURL, path pgtype.Text) *string {
	if !path.Valid {
		return nil
	}
	u := urls[path.String].URL
	return &u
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
	// 成功は 204 No Content（本文なし）。存在しない通報は 404 not_found、対応済みの通報は 409 already_resolved（docs/api/v1/admin.md）。
	huma.Register(api, auth.Require(huma.Operation{
		OperationID:   "resolve-report",
		Method:        http.MethodPost,
		Path:          "/v1/admin/reports/{id}/resolve",
		DefaultStatus: http.StatusNoContent,
		Summary:       "通報に対応する",
		Description: "管理者だけが使える（管理者でなければ 403 forbidden）。" +
			"hide なら Drop を非表示にし（すでに非表示でも受け付ける）、同じ Drop への未対応の通報をまとめて actioned にする。" +
			"dismiss なら、その通報を問題なしにする。Drop が非表示（通報で自動で非表示になったもの）なら、同じ Drop への未対応の通報も" +
			"まとめて問題なしにし、寿命が残っていれば Drop を表示に戻す。" +
			"対応した管理者と時刻を記録する。存在しない通報は 404 not_found、対応済みの通報は 409 already_resolved。" +
			"成功は 204 No Content（本文なし）。",
		Tags:   []string{"admin"},
		Errors: []int{http.StatusNotFound, http.StatusConflict},
	}, auth.Admin), h.resolveReport)
}

// resolveReport は、通報に対応する（API-09-2 で書く）。
//
// TODO(API-09-2)：
//   - 管理者の利用者 ID を auth.UserID で取り出し、reviewed_by に入れる。reviewed_at は h.now() を Go から渡す
//   - 1つのトランザクション（database.InTx）で、次の順に行う。同時に操作されても、状態を確かめてから書き換えるまでの間に割り込まれない
//     1. 通報の行から drop_id を読む（なければ 404）
//     2. Drop の行を for update でロックする（通報（drop.reportDrop）と同じく Drop の行を先にロックする。順番をそろえてデッドロックを避ける）。
//     hide と同時に来た通報は、このロックを待ってから非表示の Drop として 404 になるので、非表示の Drop に未対応の通報が残らない
//     3. 通報の行を for update でロックし、未対応（open）かを確かめる
//   - 2人の管理者が同じ通報に同時に対応しても、後の人は 3. で対応済みを見て 409 になる
//   - 存在しない通報は 404 not_found。対応済み（dismissed・actioned）の通報は 409 already_resolved で、何も変えない
//     （reviewed_by・reviewed_at も最初の対応のまま）
//   - hide：Drop を非表示（status = hidden、hidden_at）にし、同じ Drop への未対応の通報をまとめて actioned にする。
//     すでに非表示なら hidden_at は最初の時刻のまま残し、通報だけを actioned にする。地図の光の粒は DB のトリガーが消す
//   - dismiss：その通報を dismissed にする。Drop が表示中なら、Drop は表示したまま
//   - dismiss で Drop が非表示なら（通報で自動で非表示になったもの）、同じ Drop への未対応の通報もまとめて dismissed にし、
//     寿命が残っていれば status = active・hidden_at = null に戻す。寿命は延ばさない。過ぎていれば戻さない（定期の削除で消える）。
//     光の粒は DB のトリガーが作り直す（DB-13）
func (h *Handler) resolveReport(_ context.Context, _ *resolveReportInput) (*struct{}, error) {
	return nil, huma.Error501NotImplemented("not implemented")
}

// ---- DELETE /v1/admin/drops/{id}（API-09-3） ----

// deleteDropInput の ID は、パスの Drop の ID。UUID でなければ、Huma の検証が 400 invalid_request にする。
type deleteDropInput struct {
	ID string `path:"id" format:"uuid" doc:"Drop の ID"`
}

func (h *Handler) registerDeleteDrop(api huma.API) {
	// 成功は 204 No Content（本文なし。DELETE /v1/drops/{id} と同じ）。存在しない Drop は 404 not_found（docs/api/v1/admin.md）。
	huma.Register(api, auth.Require(huma.Operation{
		OperationID:   "delete-drop-as-admin",
		Method:        http.MethodDelete,
		Path:          "/v1/admin/drops/{id}",
		DefaultStatus: http.StatusNoContent,
		Summary:       "Drop を削除する（管理者）",
		Description: "管理者だけが使える（管理者でなければ 403 forbidden）。" +
			"通報がなくても Drop を削除する。寿命が尽きて定期の削除を待っているもの・非表示のものも削除する。" +
			"存在しない Drop は 404 not_found。成功は 204 No Content（本文なし）。",
		Tags:   []string{"admin"},
		Errors: []int{http.StatusNotFound},
	}, auth.Admin), h.deleteDrop)
}

// deleteDrop は、管理者として Drop を削除する（API-09-3 で書く）。
//
// TODO(API-09-3)：
//   - drops の行を、状態（非表示）や寿命にかかわらず消す（#181）。拾った記録・O2・通報は連鎖で消え、画像・音声のパスは DB のトリガー
//     （drops_enqueue_cleanup、DB-09）が storage_cleanup に入れるので、ここで Storage を呼ばなくてよい
//   - 行がなければ 404 not_found
func (h *Handler) deleteDrop(_ context.Context, _ *deleteDropInput) (*struct{}, error) {
	return nil, huma.Error501NotImplemented("not implemented")
}
