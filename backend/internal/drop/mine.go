package drop

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/chrom9103/air-drop/backend/internal/auth"
	"github.com/chrom9103/air-drop/backend/internal/location"
)

// 自分の Drop（API-06。docs/api/v1/me.md の GET /v1/me/drops、docs/api/v1/drops.md の DELETE /v1/drops/{id}）。
// SQL は backend/queries/drop_mine.sql に書く。
//
// API-06-0 で骨組み（入出力の型、登録）を作り、処理は子Issueごとに書く。
//   - API-06-1（#172）：listMyDrops（まだ 501 を返す）
//   - API-06-2（#173）：deleteDrop（まだ 501 を返す）
// 一覧の項目（dropListItem）とクエリの位置（positionQuery）は view.go にあり、GET /v1/me/catches（API-07）と共通にする。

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

// myDropItem は、自分の Drop の一覧の1件。型名は OpenAPI のスキーマ名（MyDropItem）になる。
// GET /v1/me/catches の項目（dropListItem）に、status を足した形（docs/api/v1/me.md）。
// レスポンスの型は埋め込んでも Huma がスキーマに平らに展開する（入力のタグの検証とは違う）。
type myDropItem struct {
	DropListItem
	Status string `json:"status" enum:"active,hidden" doc:"active（表示中）か hidden（通報などで非表示）"`
}

// myDropList は、GET /v1/me/drops のレスポンス。型名は OpenAPI のスキーマ名（MyDropList）になる。
// items は catchList と同じく null を許さない配列にする。空のときも、ハンドラーは空のスライス（[]myDropItem{}）を入れる。
type myDropList struct {
	Items []myDropItem `json:"items" nullable:"false" doc:"自分の Drop。寿命が残っているものだけを、残り寿命が短い順に並べる。非表示のものも含む"`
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
			"寿命が残っているものだけを、残り寿命が短い順に返す。非表示のものも含み、status で区別する。" +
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
			"他人の Drop は 403 forbidden、存在しない Drop は 404 not_found。" +
			"削除すると、地図の光の粒・拾った記録・O2・通報の記録も消え、画像・音声のファイルは削除待ちに入れて後で消す。" +
			"成功時のレスポンスは未定で、仮で 204 No Content（本文なし）を返す。",
		Tags:   []string{"drops"},
		Errors: []int{http.StatusForbidden, http.StatusNotFound},
	}, auth.Agreed), h.deleteDrop)
}

// listMyDrops は、自分の Drop の一覧を返す（API-06-1、#172 で書く）。
//
// TODO(API-06-1)：
//   - 自分が置いた（author_id が自分の）Drop のうち、寿命が残っているものを、expires_at の早い順に返す。
//     非表示（status = 'hidden'）のものも含め、status に入れる。時刻は h.now() を Go から渡す
//   - 非表示の自分の Drop の中身（preview）を本人に見せるかは未決（docs/api/v1/drops.md の未決事項）。決まるまでの扱いを PR に書く
//   - 置いた Drop がなければ、items は空の配列（null にしない）。nil のスライスのままだと null になる（myDropList の説明）
//   - in.position があれば、正確な位置（location）との距離が 25m ＋ 誤差 以内かを in_range に入れる。なければ nil
//   - in_range の判定は位置の確認（h.location.Verify）を通さず、user_last_positions も更新しない
//   - display_position はぼかした位置（display_location）。投稿者の ID と正確な位置は返さない
//   - トランザクションは要らない（読むだけ）。期限は dbTimeout
func (h *Handler) listMyDrops(_ context.Context, _ *myDropsInput) (*myDropsOutput, error) {
	return nil, huma.Error501NotImplemented("not implemented")
}

// deleteDrop は、自分の Drop を削除する（API-06-2、#173 で書く）。
//
// TODO(API-06-2)：
//   - 他人の Drop は 403 forbidden（problem.Forbidden）、存在しない Drop は 404 not_found（problem.NotFound）
//   - 非表示・寿命が尽きた（まだ消えていない）自分の Drop を消せるかを決める（仕様書には書かれていない）
//   - drops の行を消すと、drop_markers・catches・o2_events・reports は連鎖で消え、画像・音声のパスは
//     DB のトリガー（drops_enqueue_cleanup、DB-09）が storage_cleanup に入れるので、ここで Storage を呼ばなくてよい
//   - 持ち主の確認と削除の間に状態が変わらないよう、1つの SQL か1つのトランザクション（database.InTx、期限は dbTimeout）で行う
//   - 成功は 204 No Content（本文なし。仮）
func (h *Handler) deleteDrop(_ context.Context, _ *deleteInput) (*struct{}, error) {
	return nil, huma.Error501NotImplemented("not implemented")
}
