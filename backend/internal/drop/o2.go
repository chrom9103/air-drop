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
	"github.com/chrom9103/air-drop/backend/internal/database"
	"github.com/chrom9103/air-drop/backend/internal/database/sqlcgen"
	"github.com/chrom9103/air-drop/backend/internal/location"
	"github.com/chrom9103/air-drop/backend/internal/problem"
	"github.com/chrom9103/air-drop/backend/internal/profile"
)

// O2 を送る（API-05。docs/api/v1/drops.md、docs/db.md §4.3）。SQL は backend/queries/drop_o2.sql にある。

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
			"送れるのは、拾った他人の Drop と自分の Drop だけ。" +
			"拾っていない他人の Drop、寿命が尽きた・非表示・存在しない Drop は 404 not_found（区別しない）。" +
			"O2 を送っても、拾った記録は作らない。",
		Tags: []string{"drops"},
		// 422 は位置の失敗と out_of_range（入力の形の誤りは 400）
		Errors: []int{http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity},
	}, auth.Agreed), h.sendO2)
}

// エラーの文言。Drop の ID や位置の値は含めない（docs/logging-and-errors.md）。
const msgTankNotFull = "o2 tank is not full"

// sendO2 は、Drop に O2 を送り、延びた後の寿命とタンクの状態を返す（API-05-1。docs/api/v1/drops.md、docs/db.md §4.3）。
//
//   - 位置の確認からO2の記録までを、1つのトランザクションで行う（sendO2Tx）
//   - 送れるのは拾った他人の Drop と自分の Drop だけ。ほかは 404 not_found（GET /v1/drops/{id} と同じく区別しない）
//   - O2 を送っても、拾った記録（catches）は作らない
func (h *Handler) sendO2(ctx context.Context, in *o2Input) (*o2Output, error) {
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

	var result o2Result
	err = database.InTx(ctx, h.db, dbTimeout, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		result, err = h.sendO2Tx(ctx, tx, userID, dropID, in.Body.Position)
		return err
	})
	if err != nil {
		return nil, problem.OrInternal(err)
	}
	return &o2Output{Body: result}, nil
}

// sendO2Tx は、トランザクション tx の中で、位置の確認から O2 の記録までを行う（docs/db.md §4.1・§4.3）。
//
// 判定は、位置の確認 → タンク → Drop の順に行う。タンクが満タンでなければ、Drop の有無に関係なく 409 にするので、
// 拾っていない Drop の存在は明かさない。
// エラーを返すと、呼ぶ側（database.InTx）がロールバックする。位置の確認で記録した位置も取り消される（catch と同じ）。
func (h *Handler) sendO2Tx(ctx context.Context, tx pgx.Tx, userID, dropID uuid.UUID, pos location.Position) (o2Result, error) {
	now := h.now()
	nowTS := pgtype.Timestamptz{Time: now, Valid: true}
	uid := database.UUID(userID)
	did := database.UUID(dropID)

	// 1〜3：誤差の上限、キャンパスの範囲、移動速度（docs/db.md §4.1）。通ったら位置を記録する
	if err := h.location.Verify(ctx, tx, uid, pos, now); err != nil {
		return o2Result{}, err
	}

	// タンク。行をロックしてから読むので、同時に送っても1回しか通らない。
	// auth が読んだ profiles の行はトランザクションの前のものなので使わない
	q := sqlcgen.New(tx)
	lastUsed, err := q.LockTank(ctx, uid)
	if err != nil {
		return o2Result{}, err
	}
	tank := profile.Profile{}
	if lastUsed.Valid {
		tank.O2LastUsedAt = &lastUsed.Time
	}
	if _, notFull := tank.TankFullAt(now); notFull {
		return o2Result{}, problem.New(problem.TankNotFull, msgTankNotFull)
	}

	// 4：送れる Drop か（拾った他人の Drop か自分の Drop）と、Drop との距離
	target, err := q.GetO2TargetDrop(ctx, sqlcgen.GetO2TargetDropParams{
		DropID:    did,
		UserID:    uid,
		Lng:       pos.Lng,
		Lat:       pos.Lat,
		AccuracyM: pos.AccuracyM,
		Now:       nowTS,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return o2Result{}, problem.New(problem.NotFound, msgDropNotFound)
	}
	if err != nil {
		return o2Result{}, err
	}
	if !target.InRange {
		return o2Result{}, problem.New(problem.OutOfRange, msgDropOutOfRange)
	}

	extended, err := q.ExtendDropByO2(ctx, sqlcgen.ExtendDropByO2Params{DropID: did, Now: nowTS})
	if err != nil {
		return o2Result{}, err
	}
	if err := q.UseTank(ctx, sqlcgen.UseTankParams{UserID: uid, Now: nowTS}); err != nil {
		return o2Result{}, err
	}
	if err := q.InsertO2Event(ctx, sqlcgen.InsertO2EventParams{
		UserID:       uid,
		DropID:       did,
		AddedSeconds: extended.AddedSeconds,
		Now:          nowTS,
	}); err != nil {
		return o2Result{}, err
	}

	// 時刻は UTC で返す（docs/api/README.md §3.2）。pgx はローカルの時刻帯で読むので、ここで直す
	readyAt := now.Add(profile.TankRefill).UTC()
	return o2Result{
		ExpiresAt: extended.ExpiresAt.Time.UTC(),
		O2:        o2Tank{Ready: false, ReadyAt: &readyAt},
	}, nil
}
