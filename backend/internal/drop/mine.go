package drop

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chrom9103/air-drop/backend/internal/auth"
	"github.com/chrom9103/air-drop/backend/internal/database"
	"github.com/chrom9103/air-drop/backend/internal/database/sqlcgen"
	"github.com/chrom9103/air-drop/backend/internal/location"
	"github.com/chrom9103/air-drop/backend/internal/problem"
)

// 自分の Drop（API-06。docs/api/v1/me.md の GET /v1/me/drops、docs/api/v1/drops.md の DELETE /v1/drops/{id}）。
// SQL は backend/queries/drop_mine.sql に書く。
//
// API-06-0 で骨組み（入出力の型、登録）を作り、処理は子Issueごとに書く。
//   - API-06-1（#172）：listMyDrops
//   - API-06-2（#173）：deleteDrop
// 一覧の項目（DropListItem、行からの変換 listItem）とクエリの位置（positionQuery）は view.go にあり、
// GET /v1/me/catches（API-07）と共通にする。

// myDropsInput は、GET /v1/me/drops のクエリ。GET /v1/me/catches（catchesInput）と同じで、位置は任意、渡すなら3つとも渡す。
// 共通の構造体に埋め込むと Huma がタグを検証しないので、ここに直接書く（catches.go の catchesInput と同じ）。
type myDropsInput struct {
	Lat       float64 `query:"lat" minimum:"-90" maximum:"90" doc:"現在地の緯度。in_range を判定するときに渡す"`
	Lng       float64 `query:"lng" minimum:"-180" maximum:"180" doc:"現在地の経度"`
	AccuracyM float64 `query:"accuracy_m" minimum:"0" doc:"位置の誤差（m）"`

	// position は、クエリで渡された位置。渡されていなければ nil（in_range は null）。Resolve が入れる。
	position *location.Position
}

// Resolve は、クエリで位置が渡されたかを確かめる（Huma が、タグの検証の後、ハンドラーの前に呼ぶ）。
func (in *myDropsInput) Resolve(ctx huma.Context) []error {
	var errs []error
	in.position, errs = positionQuery(ctx, in.Lat, in.Lng, in.AccuracyM)
	return errs
}

// myDropList は、GET /v1/me/drops のレスポンス。型名は OpenAPI のスキーマ名（MyDropList）になる。
// 項目は GET /v1/me/catches と同じ DropListItem。非表示の Drop は返さないので、status は持たない（docs/api/v1/me.md）。
// items は catchList と同じく null を許さない配列にする。空のときも、ハンドラーは空のスライス（[]DropListItem{}）を入れる。
type myDropList struct {
	Items []DropListItem `json:"items" nullable:"false" doc:"自分の Drop。表示中で寿命が残っているものだけを、残り寿命が短い順に並べる。非表示のものは含まない"`
}

type myDropsOutput struct {
	Body myDropList
}

// deleteInput の ID は、パスの Drop の ID。UUID でなければ、Huma の検証が 400 invalid_request にする（read.go の getInput と同じ）。
type deleteInput struct {
	ID string `path:"id" format:"uuid" doc:"Drop の ID"`
}

func (h *Handler) registerMine(api huma.API) {
	huma.Register(api, auth.Require(huma.Operation{
		OperationID: "list-my-drops",
		Method:      http.MethodGet,
		Path:        "/v1/me/drops",
		Summary:     "自分の Drop の一覧を返す",
		Description: "ガイドラインに同意してから使える（未同意なら 403 guidelines_required）。" +
			"表示中で寿命が残っているものだけを、残り寿命が短い順に返す。非表示のものは返さない。" +
			"クエリで位置（lat・lng・accuracy_m。渡すなら3つとも）を渡すと、in_range に 25m ＋ 誤差 以内かを入れる（渡さなければ null）。" +
			"この位置は判定にだけ使い、位置の確認は通さず、記録もしない。",
		Tags: []string{"me"},
	}, auth.Agreed), h.listMyDrops)

	// 成功時のレスポンスは未定（docs/api/v1/drops.md）なので、仮で 204 No Content（本文なし）にする（DELETE /v1/me と同じ）。
	// 存在しない Drop は 404 not_found にする（docs/api/README.md §5 の「存在しない」）。
	huma.Register(api, auth.Require(huma.Operation{
		OperationID:   "delete-drop",
		Method:        http.MethodDelete,
		Path:          "/v1/drops/{id}",
		DefaultStatus: http.StatusNoContent,
		Summary:       "自分の Drop を削除する",
		Description: "ガイドラインに同意してから使える（未同意なら 403 guidelines_required）。" +
			"消せるのは、表示中で寿命が残っている自分の Drop だけ。" +
			"他人の Drop・非表示になった自分の Drop・寿命が尽きた自分の Drop は 403 forbidden、存在しない Drop は 404 not_found。" +
			"削除すると、地図の光の粒・拾った記録・O2・通報の記録も消え、画像・音声のファイルは削除待ちに入れて後で消す。" +
			"成功時のレスポンスは未定で、仮で 204 No Content（本文なし）を返す。",
		Tags:   []string{"drops"},
		Errors: []int{http.StatusForbidden, http.StatusNotFound},
	}, auth.Agreed), h.deleteDrop)
}

// listMyDrops は、自分の Drop の一覧を返す（API-06-1。docs/api/v1/me.md）。
//
//   - 自分が置いた（author_id が自分の）Drop のうち、表示中で寿命が残っているものを、残り寿命が短い順に返す。
//     非表示（status = 'hidden'）のものは返さない（D1 に出さないため。#225）
//   - in.position があれば、正確な位置との距離が 25m ＋ 誤差 以内かを in_range に入れる。なければ null
//   - この位置は判定にだけ使う。位置の確認（h.location.Verify）は通さず、user_last_positions も更新しない
//   - 読むだけなので、トランザクションは張らない（listCatches と同じ）
func (h *Handler) listMyDrops(ctx context.Context, in *myDropsInput) (*myDropsOutput, error) {
	userID, ok := auth.UserID(ctx)
	if !ok {
		// Require を付けているので、ここには来ない（ミドルウェアの付け忘れ）
		return nil, problem.OrInternal(errors.New("drop: user id is not in context"))
	}

	// 位置を渡さなかったときも、SQL の引数には 0 を渡す（in_range の結果は使わない）
	var pos location.Position
	if in.position != nil {
		pos = *in.position
	}

	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	rows, err := sqlcgen.New(h.db).ListMyDrops(ctx, sqlcgen.ListMyDropsParams{
		UserID:    database.UUID(userID),
		Lng:       pos.Lng,
		Lat:       pos.Lat,
		AccuracyM: pos.AccuracyM,
		Now:       pgtype.Timestamptz{Time: h.now(), Valid: true},
	})
	if err != nil {
		return nil, problem.OrInternal(err)
	}

	// 空のときも null にしない（myDropList の説明）
	items := make([]DropListItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, listItem(listRow(row), in.position != nil))
	}
	return &myDropsOutput{Body: myDropList{Items: items}}, nil
}

// エラーの detail（利用者には見せない。docs/api/README.md §5）。
const (
	msgDropNotDeletable = "drop is not deletable"
)

// deleteDrop は、自分の Drop を削除する（API-06-2。docs/api/v1/drops.md）。
//
//   - 消せるのは、表示中で寿命が残っている自分の Drop だけ。他人の Drop、非表示になった自分の Drop、
//     寿命が尽きた（まだ消えていない）自分の Drop は 403 forbidden。存在しない Drop は 404 not_found
//   - 確かめてから消すまでを 1 つの SQL（DeleteMyDrop。行を for update でロックする）で行うので、トランザクションは張らない
//   - drops の行を消すと、drop_markers・catches・o2_events・reports は連鎖で消え、画像・音声のパスは
//     DB のトリガー（drops_enqueue_cleanup、DB-09）が storage_cleanup に入れる。ここで Storage は呼ばない
//   - 成功は 204 No Content（本文なし。仮。成功時のレスポンスは仕様書で未定）
func (h *Handler) deleteDrop(ctx context.Context, in *deleteInput) (*struct{}, error) {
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

	ctx, cancel := context.WithTimeout(ctx, dbTimeout)
	defer cancel()
	row, err := sqlcgen.New(h.db).DeleteMyDrop(ctx, sqlcgen.DeleteMyDropParams{
		DropID: database.UUID(dropID),
		UserID: database.UUID(userID),
		Now:    pgtype.Timestamptz{Time: h.now(), Valid: true},
	})
	if err != nil {
		return nil, problem.OrInternal(err)
	}
	switch {
	case !row.Found:
		return nil, problem.New(problem.NotFound, msgDropNotFound)
	case !row.Deleted:
		return nil, problem.New(problem.Forbidden, msgDropNotDeletable)
	}
	// 本文のない出力を返す（Huma が DefaultStatus の 204 を書く）
	return &struct{}{}, nil
}
