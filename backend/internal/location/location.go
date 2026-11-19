// Package location は、置く・拾う・O2を送るときに共通で行う「位置の確認」を持つ（BE-08、docs/db.md §4.1）。
//
// 確かめるのは、位置の誤差の上限、キャンパスの範囲、移動速度の3つ。通ったら user_last_positions を更新する。
// Drop との距離（25m＋誤差）の判定は、各エンドポイントの SQL で行う。
// 位置は個人情報なので、ログやエラーのメッセージに含めない（docs/logging-and-errors.md）。
package location

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chrom9103/air-drop/backend/internal/database/sqlcgen"
	"github.com/chrom9103/air-drop/backend/internal/problem"
)

// Position は、リクエストで受け取る現在地（docs/api/README.md §3.1）。
// 置く・拾う・O2を送るエンドポイントの本文に position として入れる。
type Position struct {
	Lat       float64 `json:"lat" minimum:"-90" maximum:"90" doc:"緯度"`
	Lng       float64 `json:"lng" minimum:"-180" maximum:"180" doc:"経度"`
	AccuracyM float64 `json:"accuracy_m" minimum:"0" doc:"位置の誤差（m）。Geolocation API の coords.accuracy をそのまま送る"`
}

// Config は、位置の確認のしきい値。値は config（LOCATION_MAX_ACCURACY_M・LOCATION_MAX_SPEED_MPS）から渡す。
type Config struct {
	// MaxAccuracyM は、受け付ける誤差の上限（m）。
	MaxAccuracyM float64
	// MaxSpeedMPS は、受け付ける移動速度の上限（m/s）。
	MaxSpeedMPS float64
}

// Checker は、位置の確認を行う。
type Checker struct {
	cfg Config
}

// NewChecker は、しきい値を持つ Checker を返す。
func NewChecker(cfg Config) *Checker {
	return &Checker{cfg: cfg}
}

// エラーの文言。位置の値は含めない。position_rejected は偽装を検知したことをはっきり伝えない（docs/api/README.md §5）。
const (
	msgLowAccuracy      = "position accuracy is too low"
	msgOutOfCampus      = "position is outside the campus"
	msgPositionRejected = "position could not be confirmed"
)

// Verify は、誤差・キャンパスの範囲・移動速度を確かめ、通ったら今回の位置を user_last_positions に記録する。
//
//   - 断るときは problem のエラー（low_accuracy・out_of_campus・position_rejected）を返す。ハンドラーはそのまま返す。
//   - 移動速度で断ったときは位置を更新しない。前回の正しい位置を残し、偽装した位置を繰り返し送られても通さないため。
//   - db にはエンドポイントのトランザクションを渡す。profiles の行をロックし、同じ利用者の同時のリクエストを順番に処理する。
//     user_last_positions の行は初めての位置ではまだないため、必ずある profiles の行をロックする。
//   - now は Go から渡す（トランザクションの中では SQL の now() が変わらないため。テストでは任意の時刻を渡す）。
//
// DB のエラーは、位置を含まない形でそのまま返す（ハンドラーで 500 にする）。
func (c *Checker) Verify(ctx context.Context, db sqlcgen.DBTX, userID pgtype.UUID, pos Position, now time.Time) error {
	if pos.AccuracyM > c.cfg.MaxAccuracyM {
		return problem.New(problem.LowAccuracy, msgLowAccuracy)
	}

	q := sqlcgen.New(db)
	inCampus, err := q.IsInCampus(ctx, sqlcgen.IsInCampusParams{Lng: pos.Lng, Lat: pos.Lat})
	if err != nil {
		return fmt.Errorf("location: check campus: %w", err)
	}
	if !inCampus {
		return problem.New(problem.OutOfCampus, msgOutOfCampus)
	}

	if _, err := q.LockProfileForLocation(ctx, userID); err != nil {
		return fmt.Errorf("location: lock profile: %w", err)
	}

	last, err := q.GetLastPosition(ctx, sqlcgen.GetLastPositionParams{
		Lng: pos.Lng, Lat: pos.Lat, UserID: userID,
	})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		// 初めての位置。比べる相手がないので、速度は確かめない。
	case err != nil:
		return fmt.Errorf("location: get last position: %w", err)
	default:
		elapsed := now.Sub(last.RecordedAt.Time)
		if tooFast(last.DistanceM, float64(last.AccuracyM), pos.AccuracyM, elapsed, c.cfg.MaxSpeedMPS) {
			return problem.New(problem.PositionRejected, msgPositionRejected)
		}
	}

	if err := q.UpsertLastPosition(ctx, sqlcgen.UpsertLastPositionParams{
		UserID:     userID,
		Lng:        pos.Lng,
		Lat:        pos.Lat,
		AccuracyM:  float32(pos.AccuracyM),
		RecordedAt: pgtype.Timestamptz{Time: now, Valid: true},
	}); err != nil {
		return fmt.Errorf("location: record position: %w", err)
	}
	return nil
}

// tooFast は、前回の位置から不自然に速く動いたかを返す。
//
// GPS のぶれで立ち止まっていても動いたように見えるので、2点の距離から前回と今回の誤差を差し引いた距離で考える。
// 差し引いて 0 以下なら、誤差の範囲で同じ場所にいるとみなす。
// 経過時間が 0 以下（同じ時刻や時計のずれ）で、誤差を超えて動いているなら、不自然とする。
func tooFast(distanceM, prevAccuracyM, accuracyM float64, elapsed time.Duration, maxSpeedMPS float64) bool {
	moved := distanceM - prevAccuracyM - accuracyM
	if moved <= 0 {
		return false
	}
	if elapsed <= 0 {
		return true
	}
	return moved/elapsed.Seconds() > maxSpeedMPS
}
