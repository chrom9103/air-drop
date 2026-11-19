// Package upload は、画像・音声のアップロード用の署名付き URL を発行するエンドポイントを持つ（docs/api/v1/uploads.md）。
//
// Go はファイルの中身を受け取らない。形式とサイズの申告を確かめてから、Storage の署名付き URL を返し、
// ブラウザがその URL に直接アップロードする。
package upload

import (
	"context"
	"errors"
	"mime"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/chrom9103/air-drop/backend/internal/auth"
	"github.com/chrom9103/air-drop/backend/internal/problem"
	"github.com/chrom9103/air-drop/backend/internal/storage"
)

// 種類ごとのサイズの上限（バイト。DEC-08）。画質の上限ではなく、ブラウザでの圧縮が抜けて
// 元のファイル（数MB）が届くのを防ぐための値。
const (
	ImageMaxBytes = 1 << 20   // 1 MB（1,048,576）
	AudioMaxBytes = 512 << 10 // 512 KB（524,288）
)

// statusClientClosedRequest は、クライアントが切断したリクエストに付けるステータス（Huma と同じ 499）。
const statusClientClosedRequest = 499

// kindRule は、種類ごとに許可する形式（パラメーターを除いた content_type → 拡張子）とサイズの上限。
type kindRule struct {
	extensions map[string]string
	maxBytes   int64
}

// rules は、許可する種類・形式・拡張子・サイズの上限（docs/api/v1/uploads.md の表。DEC-08）。
var rules = map[string]kindRule{
	"image": {
		extensions: map[string]string{"image/webp": "webp", "image/jpeg": "jpg"},
		maxBytes:   ImageMaxBytes,
	},
	"audio": {
		extensions: map[string]string{"audio/webm": "webm", "audio/mp4": "m4a"},
		maxBytes:   AudioMaxBytes,
	},
}

// Signer は、アップロード用の署名付き URL の発行。本番は *storage.Client。テストでは偽物を渡せる。
type Signer interface {
	SignUpload(ctx context.Context, path string) (storage.SignedURL, error)
}

// Handler は、/v1/uploads のエンドポイントを持つ。
type Handler struct {
	signer Signer
}

// New は、signer で署名付き URL を発行する Handler を返す。
func New(signer Signer) *Handler {
	return &Handler{signer: signer}
}

// uploadRequest は、POST /v1/uploads のリクエストボディ。型名は OpenAPI のスキーマ名（UploadRequest）になる。
// 形の誤り（キーがない、型が違う、kind が表にない、サイズが 0 以下など）は、Huma の検証が 400 invalid_request にする。
// 形式とサイズの上限は kind との組み合わせで決まるので、ハンドラーで確かめる。
type uploadRequest struct {
	Kind        string `json:"kind" enum:"image,audio" doc:"ファイルの種類"`
	ContentType string `json:"content_type" maxLength:"255" doc:"ファイルの形式。image は image/webp か image/jpeg、audio は audio/webm か audio/mp4。;codecs=opus などのパラメーターは除いて比べる"`
	SizeBytes   int64  `json:"size_bytes" minimum:"1" doc:"ファイルのサイズ（バイト）。image は 1,048,576、audio は 524,288 まで"`
}

type uploadInput struct {
	Body uploadRequest
}

// uploadTicket は、アップロード先。型名は OpenAPI のスキーマ名（UploadTicket）になる。
type uploadTicket struct {
	Path      string    `json:"path" doc:"非公開バケット drops 内のパス（<user_id>/<uuid>.<拡張子>）。POST /v1/drops に渡す"`
	UploadURL string    `json:"upload_url" doc:"アップロード用の署名付き URL。秘密情報なので、ログに出さない"`
	ExpiresAt time.Time `json:"expires_at" doc:"署名付き URL の有効期限"`
}

type uploadOutput struct {
	Body uploadTicket
}

// Register は、/v1/uploads のエンドポイントを api に登録する。
func (h *Handler) Register(api huma.API) {
	huma.Register(api, auth.Require(huma.Operation{
		OperationID: "create-upload",
		Method:      http.MethodPost,
		Path:        "/v1/uploads",
		Summary:     "アップロード用の署名付き URL を発行する",
		Description: "ガイドラインに同意してから使える（未同意なら 403 guidelines_required）。" +
			"kind と content_type の組み合わせが許可されていない、またはサイズが上限を超えるときは 400 invalid_request。" +
			"ブラウザは受け取った upload_url に、ファイルを直接アップロードする。",
		Tags: []string{"uploads"},
	}, auth.Agreed), h.createUpload)
}

func (h *Handler) createUpload(ctx context.Context, in *uploadInput) (*uploadOutput, error) {
	ext, ok := check(in.Body)
	if !ok {
		// 入力値は返さない（docs/logging-and-errors.md）
		return nil, problem.New(problem.InvalidRequest, "content type or size is not allowed for this kind")
	}
	userID, ok := auth.UserID(ctx)
	if !ok {
		// Require を付けているので、ここには来ない（ミドルウェアの付け忘れ）
		return nil, huma.Error500InternalServerError("internal server error", errors.New("upload: user id is not in context"))
	}
	path := storage.NewObjectPath(userID, ext)
	signed, err := h.signer.SignUpload(ctx, path)
	if err != nil {
		if errors.Is(ctx.Err(), context.Canceled) {
			// クライアントが切断した。5xx として記録しない
			return nil, huma.NewError(statusClientClosedRequest, "client closed request", err)
		}
		// storage のエラーは URL・パスを含まない。problem のロガーは型名だけを出す
		return nil, huma.Error500InternalServerError("internal server error", err)
	}
	return &uploadOutput{Body: uploadTicket{
		Path:      path,
		UploadURL: signed.URL,
		ExpiresAt: signed.ExpiresAt.UTC(),
	}}, nil
}

// check は、種類・形式・サイズの組み合わせが許可されているかを確かめ、パスに付ける拡張子を返す。
// content_type は、パラメーター（;codecs=opus など）を除き、小文字にして比べる
// （MediaRecorder の Blob.type にはパラメーターが付くため）。
func check(req uploadRequest) (string, bool) {
	rule, ok := rules[req.Kind]
	if !ok {
		return "", false
	}
	// パラメーターだけが読めないとき（ErrInvalidMediaParameter）は、形式の部分は読めているので比べる
	mediaType, _, err := mime.ParseMediaType(req.ContentType)
	if err != nil && !errors.Is(err, mime.ErrInvalidMediaParameter) {
		return "", false
	}
	ext, ok := rule.extensions[mediaType]
	if !ok || req.SizeBytes < 1 || req.SizeBytes > rule.maxBytes {
		return "", false
	}
	return ext, true
}
