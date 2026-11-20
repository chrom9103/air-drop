package auth

import (
	"crypto/sha256"
	"crypto/subtle"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/danielgtaylor/huma/v2"
)

// 内部 API（/internal/...）の認証（BE-16。docs/api/v1/internal.md、docs/api/README.md §2 の Internal）。
//
// 内部 API は、利用者の JWT ではなく、共有の秘密鍵（INTERNAL_API_SECRET）の Bearer で認証する。
// 呼ぶのは GitHub Actions の定期実行だけなので、OpenAPI の仕様書には載せない。

// InternalPathPrefix は、内部 API のパスの接頭辞。この下の操作は、RequireInternal を付け忘れても AuthenticateInternal が確かめる。
const InternalPathPrefix = "/internal/"

// internalMetadataKey は、Operation.Metadata に内部 API の印を入れるキー。
const internalMetadataKey = "auth.internal"

// RequireInternal は、op を内部 API にして返す。確かめるのは AuthenticateInternal。
//   - Hidden にして、OpenAPI の仕様書に載せない
//   - Security を外し、利用者の JWT を受け付けない（Authenticate・レート制限・Authorize は素通りする）
//   - 返しうる 401 を op.Errors に足す
func RequireInternal(op huma.Operation) huma.Operation {
	op.Hidden = true
	op.Security = nil
	// 呼ぶ側のスライスと map を書き換えないよう、複製してから足す
	op.Errors = slices.Clone(op.Errors)
	if !slices.Contains(op.Errors, http.StatusUnauthorized) {
		op.Errors = append(op.Errors, http.StatusUnauthorized)
	}
	op.Metadata = maps.Clone(op.Metadata)
	if op.Metadata == nil {
		op.Metadata = map[string]any{}
	}
	op.Metadata[internalMetadataKey] = true
	return op
}

// AuthenticateInternal は、内部 API の操作（RequireInternal を付けたもの、またはパスが /internal/ で始まるもの）だけ、
// Authorization の Bearer が共有の秘密鍵 secret と一致するかを確かめる。一致しなければ 401 unauthorized で止める。
//
//   - secret が空なら、どんな値も通さない（設定漏れで内部 API が開かないよう、閉じる側に倒す）
//   - 比べるときは、両方を SHA-256 にしてから crypto/subtle で比べる。かかる時間から、秘密鍵の中身も長さも分からない
//   - 秘密鍵と受け取った値は、ログにもエラーにも出さない（エラーの文言は Authenticate と同じ）
func AuthenticateInternal(api huma.API, secret string) func(huma.Context, func(huma.Context)) {
	want := sha256.Sum256([]byte(secret))
	return func(ctx huma.Context, next func(huma.Context)) {
		if !isInternal(ctx.Operation()) {
			next(ctx)
			return
		}
		token, ok := strings.CutPrefix(ctx.Header("Authorization"), "Bearer ")
		got := sha256.Sum256([]byte(token))
		if secret == "" || !ok || token == "" || subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
			_ = huma.WriteErr(api, ctx, http.StatusUnauthorized, unauthorizedMessage)
			return
		}
		next(ctx)
	}
}

// isInternal は、op が内部 API かを返す。RequireInternal の印がなくても、パスが /internal/ で始まれば内部 API として扱う。
func isInternal(op *huma.Operation) bool {
	if marked, _ := op.Metadata[internalMetadataKey].(bool); marked {
		return true
	}
	return strings.HasPrefix(op.Path, InternalPathPrefix)
}
