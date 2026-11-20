// Package drop は、Drop を置く・拾う・読むエンドポイントを持つ（docs/api/v1/drops.md）。
//
// 投稿者の ID（author_id）と正確な位置（location）は、どのレスポンスにも含めない。
// 拾う・読む（API-04）は read.go にある。置く（API-03）は、後で別のファイルに足す。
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
	// signer は、画像・音声の読み取り用の署名付き URL を発行する。
	signer ReadSigner
	// now は、今の時刻（位置の確認に渡す）。テストでは差し替えられる。
	now func() time.Time
}

// New は、依存を持つ Handler を返す。
func New(db database.DB, loc *location.Checker, signer ReadSigner) *Handler {
	return &Handler{db: db, location: loc, signer: signer, now: time.Now}
}

// Register は、/v1/drops のエンドポイントを api に登録する。
func (h *Handler) Register(api huma.API) {
	h.registerRead(api)
}
