package drop

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chrom9103/air-drop/backend/internal/auth"
	"github.com/chrom9103/air-drop/backend/internal/database"
	"github.com/chrom9103/air-drop/backend/internal/database/sqlcgen"
	"github.com/chrom9103/air-drop/backend/internal/problem"
)

// 通報（API-08。docs/api/v1/drops.md の POST /v1/drops/{id}/reports）。SQL は backend/queries/reports.sql に書く。
//
// API-08-0 で骨組み（入出力の型、登録）を作り、処理は子Issueで書く。
//   - API-08-1（#177）：reportDrop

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
			"拾った Drop だけを通報できる。拾っていない・寿命が尽きた・非表示・存在しない Drop と、自分の Drop は 404 not_found（区別しない）。" +
			"補足（detail）が空、または空白だけなら、補足なしとして受け付ける。" +
			"同じ Drop をすでに通報していれば 409 already_reported。" +
			"異なる利用者からの未対応の通報が 3 件に達した Drop は、自動で非表示になる。" +
			"成功時のレスポンスは未定で、仮で 204 No Content（本文なし）を返す。",
		Tags:   []string{"drops"},
		Errors: []int{http.StatusNotFound, http.StatusConflict},
	}, auth.Agreed), h.reportDrop)
}

// reportHideThreshold は、Drop を自動で非表示にする、異なる利用者からの未対応の通報の数（DEC-07）。
const reportHideThreshold = 3

// エラーの detail（利用者には見せない。docs/api/README.md §5）。
const msgAlreadyReported = "drop is already reported"

// reportDrop は、Drop を通報する（API-08-1。docs/api/v1/drops.md）。
//
//   - 1つのトランザクション（database.InTx、期限は dbTimeout）で、Drop の行のロック → 通報の行 → 数える → 非表示 の順に行う
//   - 通報できるのは、拾った（catches に行がある）表示中で寿命が残る Drop だけ。拾っていない・存在しない・寿命が尽きた・
//     非表示の Drop は 404 not_found（区別しない。docs/api/README.md §5）
//   - 自分の Drop は通報できない（404）。自分の Drop には拾った記録を作らないので、上の判定で弾かれる。
//     仕様書に書かれていないため決めた扱い（#177）。消したいときは DELETE /v1/drops/{id} を使う
//   - 補足（detail）が空、または空白だけなら、補足なし（null）として受け付ける（DB の check で断られて 500 にならないように）。
//     空白以外を含むときは、前後の空白も送られたまま保存する（body_text と同じ）。仕様書に書かれていないため決めた扱い（#177）
//   - 同じ人の2回目の通報は 409 already_reported
//   - 異なる利用者からの未対応の通報が reportHideThreshold 件に達したら、Drop を非表示にする（DEC-07）。
//     地図の光の粒は DB のトリガーが消す
//   - 時刻は h.now() を Go から渡す。成功は 204 No Content（本文なし。仮）
func (h *Handler) reportDrop(ctx context.Context, in *reportInput) (*struct{}, error) {
	userID, ok := auth.UserID(ctx)
	if !ok {
		// Require を付けているので、ここには来ない（ミドルウェアの付け忘れ）
		return nil, problem.OrInternal(errors.New("drop: user id is not in context"))
	}
	dropID, err := uuid.Parse(in.ID)
	if err != nil {
		// Huma の検証（format:"uuid"）を通っているので、ここには来ない
		return nil, problem.New(problem.InvalidRequest, "drop id is not a uuid")
	}

	err = database.InTx(ctx, h.db, dbTimeout, func(ctx context.Context, tx pgx.Tx) error {
		return h.reportDropTx(ctx, tx, userID, dropID, in.Body)
	})
	if err != nil {
		return nil, problem.OrInternal(err)
	}
	// 本文のない出力を返す（Huma が DefaultStatus の 204 を書く）
	return &struct{}{}, nil
}

// reportDropTx は、トランザクション tx の中で通報を記録し、上限に達したら Drop を非表示にする。
// エラーを返すと、呼ぶ側（database.InTx）がロールバックする。
func (h *Handler) reportDropTx(ctx context.Context, tx pgx.Tx, userID, dropID uuid.UUID, body reportRequest) error {
	now := pgtype.Timestamptz{Time: h.now(), Valid: true}
	did := database.UUID(dropID)
	q := sqlcgen.New(tx)

	// Drop の行をロックする。同時に通報されても、数えるのが 1 つずつになる
	if _, err := q.LockReportableDrop(ctx, sqlcgen.LockReportableDropParams{
		UserID: database.UUID(userID),
		DropID: did,
		Now:    now,
	}); errors.Is(err, pgx.ErrNoRows) {
		return problem.New(problem.NotFound, msgDropNotFound)
	} else if err != nil {
		return err
	}

	n, err := q.InsertReport(ctx, sqlcgen.InsertReportParams{
		DropID:     did,
		ReporterID: database.UUID(userID),
		Reason:     body.Reason,
		Detail:     reportDetail(body.Detail),
		Now:        now,
	})
	if err != nil {
		return err
	}
	if n == 0 {
		return problem.New(problem.AlreadyReported, msgAlreadyReported)
	}

	reporters, err := q.CountOpenReporters(ctx, did)
	if err != nil {
		return err
	}
	if reporters >= reportHideThreshold {
		return q.HideReportedDrop(ctx, did)
	}
	return nil
}

// reportDetail は、送られた補足を DB に入れる値にする。なし・空・空白だけなら NULL（補足なし）。
func reportDetail(detail *string) pgtype.Text {
	if detail == nil || strings.TrimSpace(*detail) == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *detail, Valid: true}
}
