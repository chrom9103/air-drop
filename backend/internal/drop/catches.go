package drop

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/chrom9103/air-drop/backend/internal/auth"
	"github.com/chrom9103/air-drop/backend/internal/location"
)

// 拾った Drop の一覧（API-07。docs/api/v1/me.md）。SQL は backend/queries/drop_catches.sql に書く。
//
// API-07-0 で骨組み（入出力の型、登録）を作り、処理は子Issueで書く。
//   - API-07-1（#175）：listCatches（まだ 501 を返す）
// 一覧の項目（dropListItem）とクエリの位置（positionQuery）は view.go にあり、GET /v1/me/drops（API-06）と共通にする。

// catchesInput は、GET /v1/me/catches のクエリ。位置は任意で、渡すなら3つとも渡す（Resolve で確かめる）。
// 範囲は location.Position と同じにする。共通の構造体に埋め込むと Huma がタグを検証しないので、ここに直接書く（read.go の catchInput と同じ）。
type catchesInput struct {
	Lat       float64 `query:"lat" minimum:"-90" maximum:"90" doc:"現在地の緯度。in_range を判定するときに渡す"`
	Lng       float64 `query:"lng" minimum:"-180" maximum:"180" doc:"現在地の経度"`
	AccuracyM float64 `query:"accuracy_m" minimum:"0" doc:"位置の誤差（m）"`

	// position は、クエリで渡された位置。渡されていなければ nil（in_range は null）。Resolve が入れる。
	position *location.Position
}

// Resolve は、クエリで位置が渡されたかを確かめる（Huma が、タグの検証の後、ハンドラーの前に呼ぶ）。
func (in *catchesInput) Resolve(ctx huma.Context) []error {
	var errs []error
	in.position, errs = positionQuery(ctx, in.Lat, in.Lng, in.AccuracyM)
	return errs
}

// catchList は、GET /v1/me/catches のレスポンス。型名は OpenAPI のスキーマ名（CatchList）になる。
//
// Huma は既定でスライスを null も許す型（["array", "null"]）にするので、nullable:"false" で配列だけにする
// （フロントの型が DropListItem[] になる）。タグは OpenAPI の型を変えるだけで、nil のスライスは JSON で null になる。
// 空のときも null にしないよう、ハンドラーは nil ではなく空のスライス（[]dropListItem{}）を入れる。
type catchList struct {
	Items []dropListItem `json:"items" nullable:"false" doc:"拾った Drop。寿命が残っているものだけを、残り寿命が短い順に並べる"`
}

type catchesOutput struct {
	Body catchList
}

func (h *Handler) registerCatches(api huma.API) {
	huma.Register(api, auth.Require(huma.Operation{
		OperationID: "list-my-catches",
		Method:      http.MethodGet,
		Path:        "/v1/me/catches",
		Summary:     "拾った Drop の一覧を返す",
		Description: "ガイドラインに同意してから使える（未同意なら 403 guidelines_required）。" +
			"寿命が残っているものだけを、残り寿命が短い順に返す。" +
			"クエリで位置（lat・lng・accuracy_m。渡すなら3つとも）を渡すと、in_range に 25m ＋ 誤差 以内かを入れる（渡さなければ null）。" +
			"この位置は判定にだけ使い、位置の確認は通さず、記録もしない。",
		Tags: []string{"me"},
	}, auth.Agreed), h.listCatches)
}

// listCatches は、拾った Drop の一覧を返す（API-07-1、#175 で書く）。
//
// TODO(API-07-1)：
//   - 自分が拾った（catches）Drop のうち、表示中で寿命が残っているものを、expires_at の早い順に返す。時刻は h.now() を Go から渡す
//   - 何も拾っていなければ、items は空の配列（null にしない）。nil のスライスのままだと null になる（catchList の説明）
//   - in.position があれば、正確な位置（location）との距離が 25m ＋ 誤差 以内かを in_range に入れる。なければ nil
//   - in_range の判定は位置の確認（h.location.Verify）を通さず、user_last_positions も更新しない
//   - display_position はぼかした位置（display_location）。投稿者の ID と正確な位置は返さない
//   - トランザクションは要らない（読むだけ）。期限は dbTimeout
func (h *Handler) listCatches(_ context.Context, _ *catchesInput) (*catchesOutput, error) {
	return nil, huma.Error501NotImplemented("not implemented")
}
