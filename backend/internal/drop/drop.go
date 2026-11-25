// Package drop は、利用者が Drop を扱うエンドポイントを持つ（docs/api/v1/drops.md、docs/api/v1/me.md）。
//
// 投稿者の ID（author_id）と正確な位置（location）は、どのレスポンスにも含めない。
//
// URL ではなく、扱うデータで分ける。/v1/me/drops・/v1/me/catches も Drop の一覧なので、このパッケージに置く。
// 管理者の操作（/v1/admin/...）は internal/admin に置く。ファイルはタスクごとに分け、SQL も同じ名前で分ける（docs/backend.md）。
//
//	drop.go     Handler（依存）と Register
//	view.go     レスポンス（dropView、一覧の項目）とクエリの位置の共通の部分
//	place.go    API-03  POST /v1/drops（queries/drop_place.sql）
//	read.go     API-04  POST /v1/drops/{id}/catch、GET /v1/drops/{id}（queries/drop_read.sql）
//	o2.go       API-05  POST /v1/drops/{id}/o2（queries/drop_o2.sql）
//	mine.go     API-06  GET /v1/me/drops、DELETE /v1/drops/{id}（queries/drop_mine.sql）
//	catches.go  API-07  GET /v1/me/catches（queries/drop_catches.sql）
//	report.go   API-08  POST /v1/drops/{id}/reports（queries/reports.sql）
//
// 今あるのは drop.go・view.go・place.go・read.go・o2.go・mine.go・catches.go。ほかのファイルは、各タスクの骨組み（API-xx-0）で作る。
package drop

import (
	"context"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/chrom9103/air-drop/backend/internal/database"
	"github.com/chrom9103/air-drop/backend/internal/location"
	"github.com/chrom9103/air-drop/backend/internal/storage"
)

// ReadSigner は、画像・音声を読むための署名付き URL の発行。本番は *storage.Client。テストでは偽物を渡せる。
// 画像と音声を1回の要求でまとめて発行する（paths が空なら Storage を呼ばない）。
type ReadSigner interface {
	SignReadMany(ctx context.Context, paths []string) (map[string]storage.SignedURL, error)
}

// Handler は、/v1/drops のエンドポイントを持つ。
type Handler struct {
	// db は、エンドポイントのトランザクションを始めるのに使う（本番は *pgxpool.Pool、統合テストはトランザクション）。
	db database.DB
	// location は、置く・拾うときの位置の確認（BE-08。誤差の上限、キャンパスの範囲、移動速度）。
	location *location.Checker
	// blurrer は、置くときに地図に出す位置（display_location）をぼかす（BE-09）。位置の確認を通った位置だけを渡す。
	blurrer *location.Blurrer
	// signer は、画像・音声の読み取り用の署名付き URL を発行する。
	signer ReadSigner
	// now は、今の時刻（位置の確認に渡す）。テストでは差し替えられる。
	now func() time.Time
}

// New は、依存を持つ Handler を返す。
func New(db database.DB, loc *location.Checker, blurrer *location.Blurrer, signer ReadSigner) *Handler {
	return &Handler{db: db, location: loc, blurrer: blurrer, signer: signer, now: time.Now}
}

// dbTimeout は、1つのリクエストで DB（トランザクション全体）を待つ上限。profile.QueryTimeout と同じ値にする。
// 位置の確認は profiles の行をロックするので、待ち続けて同じ利用者の他のリクエストを止めないようにする。
const dbTimeout = 5 * time.Second

// Register は、このパッケージのエンドポイントを api に登録する。
// 各ファイルの registerXxx を呼ぶだけにする（骨組みのタスクでは、ここに1行足す）。
func (h *Handler) Register(api huma.API) {
	h.registerPlace(api)
	h.registerRead(api)
	h.registerO2(api)
	h.registerMine(api)
	h.registerCatches(api)
}
