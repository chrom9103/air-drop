package drop

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chrom9103/air-drop/backend/internal/storage"
)

// Drop の中身のレスポンス（dropView）を作る部分。拾う・読む（read.go）で使う。
// 一覧（API-06・API-07）の項目の形も、ここに足す。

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

// dropContent は、レスポンス（dropView）を作るための Drop の中身。投稿者の ID と正確な位置は持たない。
// 各エンドポイントは、sqlc の行からこの形にして view に渡す。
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
// DB のトランザクションの外（コミットした後）で呼ぶ。Storage の応答を待つ間、行のロックを持たないため。
// Storage の失敗はそのまま返す（URL・パスを含まない）。ハンドラーは problem.OrInternal で 500 にする。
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
		if urls, err = h.signer.SignReadMany(ctx, paths); err != nil {
			return dropView{}, err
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
