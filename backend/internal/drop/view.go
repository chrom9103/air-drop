package drop

import (
	"context"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chrom9103/air-drop/backend/internal/database/sqlcgen"
	"github.com/chrom9103/air-drop/backend/internal/location"
	"github.com/chrom9103/air-drop/backend/internal/storage"
)

// Drop の中身のレスポンス（dropView）を作る部分。拾う・読む（read.go）で使う。
// 一覧（API-06・API-07）の項目の形とクエリの位置も、ここに置く（ファイルの後半）。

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
	IsReported      bool      `json:"is_reported" doc:"自分がこの Drop を通報済みか（通報への対応の状態は問わない）"`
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
	IsReported      bool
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
		IsReported:  c.IsReported,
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

// 一覧（GET /v1/me/catches（API-07）、GET /v1/me/drops（API-06））の項目。docs/api/v1/me.md。
// 投稿者の ID と正確な位置は持たない。位置はぼかした位置（display_position）と、距離の判定（in_range）だけを返す。

// DropListItem は、一覧の1件。型名は OpenAPI のスキーマ名（DropListItem）になる。
// GET /v1/me/catches と GET /v1/me/drops で同じ形にする（自分の Drop の一覧は、非表示のものを返さないので status を持たない）。
type DropListItem struct {
	ID              string          `json:"id" format:"uuid" doc:"Drop の ID"`
	ExpiresAt       time.Time       `json:"expires_at" doc:"寿命が尽きる時刻"`
	DisplayName     string          `json:"display_name" doc:"投稿時の表示名"`
	Preview         dropPreview     `json:"preview" doc:"中身の見出し"`
	DisplayPosition displayPosition `json:"display_position" doc:"ぼかした位置。地図上の位置へ飛ぶのに使う"`
	InRange         *bool           `json:"in_range" nullable:"true" doc:"今の位置から 25m ＋ 誤差 以内か。クエリで位置を渡さなければ null"`
}

// dropPreview は、一覧に出す中身の見出し。型名は OpenAPI のスキーマ名（DropPreview）になる。
type dropPreview struct {
	Text     *string `json:"text" nullable:"true" doc:"本文。ないときは null"`
	HasImage bool    `json:"has_image" doc:"画像があるか"`
	HasAudio bool    `json:"has_audio" doc:"音声があるか"`
}

// displayPosition は、ぼかした位置（drops.display_location）。型名は OpenAPI のスキーマ名（DisplayPosition）になる。
// 正確な位置（location）は、どのレスポンスにも含めない。
type displayPosition struct {
	Lat float64 `json:"lat" doc:"緯度"`
	Lng float64 `json:"lng" doc:"経度"`
}

// listRow は、一覧の SQL の1行（ListCatches・ListMyDrops。列と並びを同じにしている）。
// ListMyDropsRow は項目が同じなので、この型に変換して渡す（列を片方だけ変えると、変換がコンパイルできなくなる）。
type listRow = sqlcgen.ListCatchesRow

// listItem は、一覧の SQL の1行から項目を作る。withRange が false（クエリで位置を渡さなかった）なら、in_range は null。
func listItem(row listRow, withRange bool) DropListItem {
	item := DropListItem{
		ID: uuid.UUID(row.ID.Bytes).String(),
		// 時刻は UTC で返す（docs/api/README.md §3.2）。pgx はローカルの時刻帯で読むので、ここで直す
		ExpiresAt:   row.ExpiresAt.Time.UTC(),
		DisplayName: row.DisplayName,
		Preview: dropPreview{
			Text:     textPtr(row.BodyText),
			HasImage: row.HasImage,
			HasAudio: row.HasAudio,
		},
		DisplayPosition: displayPosition{Lat: row.DisplayLat, Lng: row.DisplayLng},
	}
	if withRange {
		inRange := row.InRange
		item.InRange = &inRange
	}
	return item
}

// 一覧のクエリの位置（lat・lng・accuracy_m）は、in_range の判定にだけ使う（docs/api/README.md §3.1）。
// 位置の確認（誤差の上限、キャンパスの範囲、移動速度）は通さず、user_last_positions も更新しない。
// 値の範囲は入力の型のタグで Huma が検証する（location.Position と同じ範囲）。渡したかどうかは positionQuery で確かめる。

// positionQueryKeys は、一覧のクエリで位置を表すキー。
var positionQueryKeys = []string{"lat", "lng", "accuracy_m"}

// positionQuery は、クエリで位置が渡されたかを確かめ、渡されていれば位置を返す（なければ nil）。
// 3つのうち一部だけを渡したときは、入力の形の誤り（400 invalid_request）にする。
// 入力の型の Resolve から呼ぶ。返したエラーは Huma が検証のエラー（422）にし、internal/problem が 400 にする。
func positionQuery(ctx huma.Context, lat, lng, accuracyM float64) (*location.Position, []error) {
	u := ctx.URL()
	q := u.Query()
	var set int
	for _, k := range positionQueryKeys {
		if q.Has(k) {
			set++
		}
	}
	switch set {
	case 0:
		return nil, nil
	case len(positionQueryKeys):
		return &location.Position{Lat: lat, Lng: lng, AccuracyM: accuracyM}, nil
	}
	var errs []error
	for _, k := range positionQueryKeys {
		if !q.Has(k) {
			errs = append(errs, &huma.ErrorDetail{
				Location: "query." + k,
				Message:  "lat, lng and accuracy_m must be given together",
			})
		}
	}
	return nil, errs
}
