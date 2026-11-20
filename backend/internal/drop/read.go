package drop

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chrom9103/air-drop/backend/internal/auth"
	"github.com/chrom9103/air-drop/backend/internal/database/sqlcgen"
	"github.com/chrom9103/air-drop/backend/internal/location"
	"github.com/chrom9103/air-drop/backend/internal/problem"
	"github.com/chrom9103/air-drop/backend/internal/storage"
)

// 拾う・読む（API-04。docs/api/v1/drops.md、docs/db.md §4.2）。
//
// API-04-0 で骨組み（入出力の型、登録）を作り、処理は子Issueごとに書く。
//   - API-04-1（#167）：catchDrop（書いた）
//   - API-04-2（#168）：getDrop（まだ 501 を返す）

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

// dbTimeout は、1つのリクエストで DB（トランザクション全体）を待つ上限。profile.QueryTimeout と同じ値にする。
// 位置の確認は profiles の行をロックするので、待ち続けて同じ利用者の他のリクエストを止めないようにする。
const dbTimeout = 5 * time.Second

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
		return nil, huma.Error500InternalServerError("internal server error", errors.New("drop: user id is not in context"))
	}
	dropID, err := uuid.Parse(in.ID)
	if err != nil {
		// Huma の検証（format:"uuid"）を通っているので、ここには来ない
		return nil, problem.New(problem.InvalidRequest, "drop id is not a uuid")
	}

	content, err := h.catch(ctx, userID, dropID, in.Body.Position)
	if err != nil {
		return nil, err
	}
	view, err := h.view(ctx, content)
	if err != nil {
		return nil, err
	}
	return &dropOutput{Body: view}, nil
}

// catch は、位置の確認から拾った記録までを1つのトランザクションで行い、拾った Drop の中身を返す（docs/db.md §4.1・§4.2）。
//
// 断るとき（位置の確認、404、422）は、トランザクションをロールバックする。位置の確認で記録した位置（user_last_positions）も
// 取り消されるので、断られたリクエストを重ねて、位置だけを動かすことはできない。
// 返すエラーは、そのままレスポンスにできるもの（problem のエラーか 500）。
func (h *Handler) catch(ctx context.Context, userID, dropID uuid.UUID, pos location.Position) (dropContent, error) {
	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	now := h.now()

	tx, err := h.db.Begin(ctx)
	if err != nil {
		return dropContent{}, internalError(err)
	}
	// コミットした後の Rollback は何もしない。途中で return したときは、ここで位置の記録も含めて取り消す。
	defer func() { _ = tx.Rollback(ctx) }()

	// 1〜3：誤差の上限、キャンパスの範囲、移動速度（docs/db.md §4.1）。通ったら位置を記録する
	if err := h.location.Verify(ctx, tx, pgUUID(userID), pos, now); err != nil {
		return dropContent{}, verifyError(err)
	}

	// 4：Drop との距離。寿命と表示中かも、同じ問い合わせで確かめる
	q := sqlcgen.New(tx)
	row, err := q.GetCatchableDrop(ctx, sqlcgen.GetCatchableDropParams{
		DropID:    pgUUID(dropID),
		UserID:    pgUUID(userID),
		Lng:       pos.Lng,
		Lat:       pos.Lat,
		AccuracyM: pos.AccuracyM,
		Now:       pgtype.Timestamptz{Time: now, Valid: true},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return dropContent{}, problem.New(problem.NotFound, msgDropNotFound)
	}
	if err != nil {
		return dropContent{}, internalError(err)
	}
	if !row.InRange {
		return dropContent{}, problem.New(problem.OutOfRange, msgDropOutOfRange)
	}

	// 自分の Drop は記録しない（D1 といつでも読める。D2 に重ねて載せない）
	if !row.IsMine {
		if err := q.InsertCatch(ctx, sqlcgen.InsertCatchParams{UserID: pgUUID(userID), DropID: pgUUID(dropID)}); err != nil {
			return dropContent{}, internalError(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return dropContent{}, internalError(err)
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

// dropContent は、レスポンス（dropView）を作るための Drop の中身。投稿者の ID と正確な位置は持たない。
// 拾う（catch）と読む（API-04-2）で、DB の行からこの形にして view に渡す。
type dropContent struct {
	ID              uuid.UUID
	DisplayName     string
	BodyText        pgtype.Text
	ImagePath       pgtype.Text
	AudioPath       pgtype.Text
	AudioDurationMS pgtype.Int4
	ExpiresAt       time.Time
	IsMine          bool
}

// view は、Drop の中身からレスポンスを作る。画像・音声があれば、読み取り用の署名付き URL を1回の要求でまとめて発行する。
// DB のトランザクションの外で呼ぶ（Storage の応答を待つ間、行のロックを持たないため）。
func (h *Handler) view(ctx context.Context, c dropContent) (dropView, error) {
	var paths []string
	for _, p := range []pgtype.Text{c.ImagePath, c.AudioPath} {
		if p.Valid {
			paths = append(paths, p.String)
		}
	}
	var urls map[string]storage.SignedURL
	if len(paths) > 0 {
		var err error
		urls, err = h.signer.SignReadMany(ctx, paths)
		if err != nil {
			// storage のエラーは URL・パスを含まない。クライアントの切断は、書き出すときに problem が 499 にする
			return dropView{}, internalError(err)
		}
	}
	v := dropView{
		ID:          c.ID.String(),
		BodyText:    textPtr(c.BodyText),
		ImageURL:    signedURLPtr(urls, c.ImagePath),
		AudioURL:    signedURLPtr(urls, c.AudioPath),
		ExpiresAt:   c.ExpiresAt.UTC(),
		DisplayName: c.DisplayName,
		IsMine:      c.IsMine,
	}
	if c.AudioDurationMS.Valid {
		d := c.AudioDurationMS.Int32
		v.AudioDurationMS = &d
	}
	return v, nil
}

// verifyError は、位置の確認（location.Verify）のエラーをレスポンスにする。
// 断ったとき（low_accuracy など）は problem のエラーなのでそのまま返し、DB のエラーは 500 にする。
func verifyError(err error) error {
	var se huma.StatusError
	if errors.As(err, &se) {
		return err
	}
	return internalError(err)
}

// internalError は、原因の err を付けた 500。problem は err の型名だけを記録し、クライアントの切断なら 499 にする。
func internalError(err error) error {
	return huma.Error500InternalServerError("internal server error", err)
}

// pgUUID は、uuid.UUID を sqlc の引数の型にする。
func pgUUID(id uuid.UUID) pgtype.UUID {
	return pgtype.UUID{Bytes: id, Valid: true}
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

// getDrop は、Drop の中身を返す（API-04-2、#168 で書く）。
//
// TODO(API-04-2)：
//   - 拾った Drop か自分の Drop だけを返す。それ以外と、寿命が尽きた・非表示・存在しない Drop は 404 not_found
//   - 画像・音声は h.signer.SignReadMany で読み取り用の署名付き URL を発行して返す（Go を経由しない）
//   - is_mine は自分の Drop か。投稿者の ID は返さない
func (h *Handler) getDrop(_ context.Context, _ *getInput) (*dropOutput, error) {
	return nil, huma.Error501NotImplemented("not implemented")
}
