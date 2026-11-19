//go:build acceptance

package acceptance

import (
	"time"

	"github.com/chrom9103/air-drop/backend/internal/problem"
)

// 仕様書で「未決」「案」「未定」になっている値を、仮の値としてここにまとめる。
// 値が決まったら、ここと仕様書を同じ PR で直す。テストの本体には仮の値を直接書かない。
const (
	// provisionalNicknameMaxRunes は、ニックネームとハンドルネームの文字数の上限（前後の空白を除く）。
	// 1〜16字に決まった（docs/api/v1/me.md。ハンドルネームは docs/api/v1/drops.md でニックネームと同じ）。
	// 仮の値ではなくなったが、使っているテストが多いため、名前は変えずにここに置いている。
	provisionalNicknameMaxRunes = 16

	// provisionalAccuracyLimitM は、位置の誤差の上限（docs/db.md §4.1、案：50m。DEC-06 で決める）。
	provisionalAccuracyLimitM = 50.0

	// provisionalMaxSpeedMPS は、移動速度の上限（m/s）（docs/db.md §4.1、案：秒速10m。DEC-06 で決める）。
	// テストでは、この値から十分離れた速度（2 倍以上・10 分の 1 以下。positions_test.go の checkSpeedFixture）だけを使う。
	provisionalMaxSpeedMPS = 10.0

	// provisionalBlurMaxM は、ぼかした位置をずらす幅の上限（docs/db.md §4.6、仮：5m）。
	provisionalBlurMaxM = 5.0

	// provisionalImageContentType は、許可する画像の形式（docs/api/v1/uploads.md、案：WebP。DEC-08 で決める）。
	provisionalImageContentType = "image/webp"
	// provisionalImageMaxBytes は、画像のサイズの上限（案：1MB。1,000,000 と 1,048,576 のどちらでも通るよう、
	// 境界ではなく十分小さい値・十分大きい値で確かめる）。
	provisionalImageMaxBytes = 1 << 20
	// provisionalDisallowedContentType は、どの案でも許可しない形式。
	provisionalDisallowedContentType = "application/pdf"

	// provisionalSignedURLTTL は、署名付き URL の有効期限（docs/api/README.md §3.4、案：10分）。
	provisionalSignedURLTTL = 10 * time.Minute

	// provisionalReportReason は、通報の理由の値（docs/api/v1/drops.md の例。選択肢は DEC-07 で決める）。
	provisionalReportReason = "targets_person"
)

// 仕様書に書かれていない期待値を、推定で置いたもの。実装のときに仕様書へ書き足すか、ここを直す。
var (
	// presumedForeignPathCode は、他人のフォルダの image_path・audio_path で Drop を置いたときの code。
	// docs/api/v1/uploads.md は「自分のフォルダのファイルしか使えないようにする」とだけ書いている。
	presumedForeignPathCode = problem.InvalidRequest

	// presumedReportUnreachableCode は、拾っていない・存在しない Drop を通報したときの code。
	// GET /v1/drops/{id} と同じく、存在を明かさない 404 にする推定。
	presumedReportUnreachableCode = problem.NotFound

	// presumedAdminMissingCode は、管理用 API で存在しない通報・Drop を指定したときの code。
	presumedAdminMissingCode = problem.NotFound
)
