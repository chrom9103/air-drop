package drop

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chrom9103/air-drop/backend/internal/auth"
	"github.com/chrom9103/air-drop/backend/internal/database"
	"github.com/chrom9103/air-drop/backend/internal/database/sqlcgen"
	"github.com/chrom9103/air-drop/backend/internal/location"
	"github.com/chrom9103/air-drop/backend/internal/problem"
)

// 拾う・読む（API-04。docs/api/v1/drops.md、docs/db.md §4.2）。SQL は backend/queries/drop_read.sql。
//
// API-04-0 で骨組み（入出力の型、登録）を作り、処理は子Issueごとに書く。
//   - API-04-1（#167）：catchDrop（書いた）
//   - API-04-2（#168）：getDrop（書いた）
// レスポンス（dropView）を作る部分は view.go にある。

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

// エラーの文言。Drop の ID や位置の値は含めない（docs/logging-and-errors.md）。
const (
	msgDropNotFound   = "drop not found"
	msgDropOutOfRange = "drop is out of range"
)

// catchDrop は、Drop を拾い、中身を返す（API-04-1。docs/api/v1/drops.md、docs/db.md §4.2）。
//
//   - 位置の確認から拾った記録までを、1つのトランザクションで行う（catch）
//   - 寿命が尽きた・非表示・存在しない Drop は 404 not_found（区別しない）。遠ければ 422 out_of_range
//   - 自分の Drop も拾える（中身を返す）が、catches には記録しない。D2（拾った Drop）は他人の Drop だけにする
//   - 署名付き URL は、コミットした後で発行する（view）
func (h *Handler) catchDrop(ctx context.Context, in *catchInput) (*dropOutput, error) {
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

	var content dropContent
	err = database.InTx(ctx, h.db, dbTimeout, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		content, err = h.catch(ctx, tx, userID, dropID, in.Body.Position)
		return err
	})
	if err != nil {
		// 断ったとき（位置の確認、404、422）は problem のエラーなのでそのまま、DB の失敗は 500 にする
		return nil, problem.OrInternal(err)
	}
	view, err := h.view(ctx, content)
	if err != nil {
		return nil, problem.OrInternal(err)
	}
	return &dropOutput{Body: view}, nil
}

// catch は、トランザクション tx の中で、位置の確認から拾った記録までを行い、拾った Drop の中身を返す（docs/db.md §4.1・§4.2）。
//
// エラーを返すと、呼ぶ側（database.InTx）がロールバックする。位置の確認で記録した位置（user_last_positions）も
// 取り消されるので、断られたリクエストを重ねて、位置だけを動かすことはできない。
func (h *Handler) catch(ctx context.Context, tx pgx.Tx, userID, dropID uuid.UUID, pos location.Position) (dropContent, error) {
	now := h.now()

	// 1〜3：誤差の上限、キャンパスの範囲、移動速度（docs/db.md §4.1）。通ったら位置を記録する
	if err := h.location.Verify(ctx, tx, database.UUID(userID), pos, now); err != nil {
		return dropContent{}, err
	}

	// 4：Drop との距離。寿命と表示中かも、同じ問い合わせで確かめる
	q := sqlcgen.New(tx)
	row, err := q.GetCatchableDrop(ctx, sqlcgen.GetCatchableDropParams{
		DropID:    database.UUID(dropID),
		UserID:    database.UUID(userID),
		Lng:       pos.Lng,
		Lat:       pos.Lat,
		AccuracyM: pos.AccuracyM,
		Now:       pgtype.Timestamptz{Time: now, Valid: true},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return dropContent{}, problem.New(problem.NotFound, msgDropNotFound)
	}
	if err != nil {
		return dropContent{}, err
	}
	if !row.InRange {
		return dropContent{}, problem.New(problem.OutOfRange, msgDropOutOfRange)
	}

	// 自分の Drop は記録しない（D1 といつでも読める。D2 に重ねて載せない）
	if !row.IsMine {
		if err := q.InsertCatch(ctx, sqlcgen.InsertCatchParams{
			UserID: database.UUID(userID),
			DropID: database.UUID(dropID),
		}); err != nil {
			return dropContent{}, err
		}
	}
	return dropContent{
		ID:              dropID,
		DisplayName:     row.DisplayName,
		BodyText:        row.BodyText,
		ImagePath:       row.ImagePath,
		AudioPath:       row.AudioPath,
		AudioDurationMS: row.AudioDurationMs,
		ExpiresAt:       row.ExpiresAt.Time,
		IsMine:          row.IsMine,
	}, nil
}

// getDrop は、拾った Drop か自分の Drop の中身を返す（API-04-2。docs/api/v1/drops.md）。
//
//   - 位置は使わない。一度拾えば、離れていても読める
//   - 拾っていない他人の Drop、寿命が尽きた・非表示・存在しない Drop は 404 not_found（区別しない）
//   - 非表示の自分の Drop を投稿者本人に見せるかは未決。決まるまでは、本人にも 404 を返す
//   - 読むだけなので、トランザクションは張らない。署名付き URL は、DB を読んだ後で発行する（view）
func (h *Handler) getDrop(ctx context.Context, in *getInput) (*dropOutput, error) {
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

	content, err := h.readable(ctx, userID, dropID)
	if err != nil {
		return nil, problem.OrInternal(err)
	}
	view, err := h.view(ctx, content)
	if err != nil {
		return nil, problem.OrInternal(err)
	}
	return &dropOutput{Body: view}, nil
}

// readable は、利用者 userID が読める Drop の中身を返す。読めなければ 404 not_found の problem のエラーを返す。
func (h *Handler) readable(ctx context.Context, userID, dropID uuid.UUID) (dropContent, error) {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()

	row, err := sqlcgen.New(h.db).GetReadableDrop(ctx, sqlcgen.GetReadableDropParams{
		UserID: database.UUID(userID),
		DropID: database.UUID(dropID),
		Now:    pgtype.Timestamptz{Time: h.now(), Valid: true},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return dropContent{}, problem.New(problem.NotFound, msgDropNotFound)
	}
	if err != nil {
		return dropContent{}, err
	}
	return dropContent{
		ID:              dropID,
		DisplayName:     row.DisplayName,
		BodyText:        row.BodyText,
		ImagePath:       row.ImagePath,
		AudioPath:       row.AudioPath,
		AudioDurationMS: row.AudioDurationMs,
		ExpiresAt:       row.ExpiresAt.Time,
		IsMine:          row.IsMine,
	}, nil
}
