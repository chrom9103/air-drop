// Package config は、環境変数からサーバーの設定を読み込む。
package config

import (
	"fmt"
	"log/slog"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/chrom9103/air-drop/backend/internal/location"
)

// Config はサーバーの設定。
type Config struct {
	// Port は待ち受けるポート番号。Cloud Run は PORT 環境変数で指定する。
	Port int
	// LogLevel は出力するログの最低レベル。
	LogLevel slog.Level
	// DatabaseURL は DB の接続文字列。パスワードを含むため、ログやエラーに出さない。
	DatabaseURL string
	// SupabaseURL は Supabase のプロジェクトの URL。JWKS（JWT の公開鍵）の取得と、発行元（iss）の確認に使う。
	SupabaseURL string
	// SupabaseServiceRoleKey は Supabase のサービス権限のキー（新しい形式の secret key、sb_secret_…）。
	// Storage の署名付き URL の発行と、利用者の削除に使う。秘密情報なので、ログやエラーに出さない。
	SupabaseServiceRoleKey string
	// InternalAPISecret は、内部 API（/internal/...）の共有の秘密鍵。GitHub Actions の定期実行が Bearer で送る。
	// 秘密情報なので、ログやエラーに出さない。
	InternalAPISecret string
	// StorageSignedURLTTL は、Storage の署名付き URL（アップロード用・読み取り用）の有効期限。
	StorageSignedURLTTL time.Duration
	// LocationMaxAccuracyM は、位置の確認で受け付ける誤差の上限（m）。
	LocationMaxAccuracyM float64
	// LocationMaxSpeedMPS は、位置の確認で受け付ける移動速度の上限（m/s）。
	LocationMaxSpeedMPS float64
	// LocationBlurRadiusM は、地図に出す位置（display_location）を、元の位置からずらす最大の距離（m）。
	LocationBlurRadiusM float64
	// CORSAllowedOrigins は、CORS で許可するフロントのオリジン（`https://example.workers.dev` の形）。
	// 空なら、どのオリジンも許可しない。
	CORSAllowedOrigins []string
	// RateLimitPerMinute は、利用者ごとに1分あたりに受け付けるリクエスト数の上限。
	RateLimitPerMinute int
}

const (
	defaultPort     = 8080
	defaultLogLevel = slog.LevelInfo
	// 位置の確認のしきい値は仮の値。QA-01 の実測から DEC-06 で決め、環境変数で差し替える。
	defaultLocationMaxAccuracyM = 50
	defaultLocationMaxSpeedMPS  = 10
	// ぼかす幅は仮の値（docs/db.md §4.6）。QA-01 の実測から見直し、環境変数で差し替える。
	defaultLocationBlurRadiusM = 5
	// 利用者ごとのリクエスト数の上限は仮の値（docs/api/README.md §6 の未決）。環境変数で差し替える。
	defaultRateLimitPerMinute = 60
	// 署名付き URL の有効期限は仮の値（docs/api/README.md §6 の未決。案：10分）。環境変数で差し替える。
	defaultStorageSignedURLTTL = 10 * time.Minute
	// serviceRoleKeyPrefix は、新しい形式の secret key の接頭辞。従来の service_role の JWT は使わない。
	serviceRoleKeyPrefix = "sb_secret_"
)

// Load は環境変数から設定を読み込む。getenv には os.Getenv を渡す（テストでは差し替える）。
// 値が不正なときはエラーを返す。エラーには環境変数の名前だけを含め、値は含めない。
func Load(getenv func(string) string) (Config, error) {
	cfg := Config{
		Port:                 defaultPort,
		LogLevel:             defaultLogLevel,
		LocationMaxAccuracyM: defaultLocationMaxAccuracyM,
		LocationMaxSpeedMPS:  defaultLocationMaxSpeedMPS,
		RateLimitPerMinute:   defaultRateLimitPerMinute,
		StorageSignedURLTTL:  defaultStorageSignedURLTTL,
		LocationBlurRadiusM:  defaultLocationBlurRadiusM,
	}

	if v := getenv("PORT"); v != "" {
		port, err := strconv.Atoi(v)
		if err != nil || port < 1 || port > 65535 {
			return Config{}, fmt.Errorf("config: PORT must be an integer between 1 and 65535")
		}
		cfg.Port = port
	}

	if v := getenv("LOG_LEVEL"); v != "" {
		level, err := parseLogLevel(v)
		if err != nil {
			return Config{}, err
		}
		cfg.LogLevel = level
	}

	cfg.DatabaseURL = getenv("DATABASE_URL")
	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("config: DATABASE_URL is required")
	}

	cfg.SupabaseURL = strings.TrimRight(getenv("SUPABASE_URL"), "/")
	if !strings.HasPrefix(cfg.SupabaseURL, "https://") {
		return Config{}, fmt.Errorf("config: SUPABASE_URL is required and must start with https://")
	}

	cfg.SupabaseServiceRoleKey = getenv("SUPABASE_SERVICE_ROLE_KEY")
	if !strings.HasPrefix(cfg.SupabaseServiceRoleKey, serviceRoleKeyPrefix) ||
		len(cfg.SupabaseServiceRoleKey) == len(serviceRoleKeyPrefix) {
		return Config{}, fmt.Errorf("config: SUPABASE_SERVICE_ROLE_KEY is required and must be a secret key (sb_secret_...)")
	}

	// 空のまま起動すると内部 API が使えないので、設定漏れに起動時に気づけるよう必須にする。長さの下限は仕様にないので設けない
	cfg.InternalAPISecret = getenv("INTERNAL_API_SECRET")
	if cfg.InternalAPISecret == "" {
		return Config{}, fmt.Errorf("config: INTERNAL_API_SECRET is required")
	}

	if v := getenv("STORAGE_SIGNED_URL_TTL_SECONDS"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return Config{}, fmt.Errorf("config: STORAGE_SIGNED_URL_TTL_SECONDS must be a positive integer")
		}
		cfg.StorageSignedURLTTL = time.Duration(n) * time.Second
	}

	if v := getenv("LOCATION_MAX_ACCURACY_M"); v != "" {
		f, err := parsePositive("LOCATION_MAX_ACCURACY_M", v)
		if err != nil {
			return Config{}, err
		}
		cfg.LocationMaxAccuracyM = f
	}

	if v := getenv("LOCATION_MAX_SPEED_MPS"); v != "" {
		f, err := parsePositive("LOCATION_MAX_SPEED_MPS", v)
		if err != nil {
			return Config{}, err
		}
		cfg.LocationMaxSpeedMPS = f
	}

	if v := getenv("LOCATION_BLUR_RADIUS_M"); v != "" {
		f, err := parsePositive("LOCATION_BLUR_RADIUS_M", v)
		if err != nil {
			return Config{}, err
		}
		// 単位の間違い（5000 など）で表示位置が大きくずれないよう、上限を超えたら起動を止める
		if f > location.MaxBlurRadiusM {
			return Config{}, fmt.Errorf("config: LOCATION_BLUR_RADIUS_M must be at most %d", location.MaxBlurRadiusM)
		}
		cfg.LocationBlurRadiusM = f
	}

	origins, err := parseOrigins(getenv("CORS_ALLOWED_ORIGINS"))
	if err != nil {
		return Config{}, err
	}
	cfg.CORSAllowedOrigins = origins

	if v := getenv("RATE_LIMIT_PER_MINUTE"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return Config{}, fmt.Errorf("config: RATE_LIMIT_PER_MINUTE must be a positive integer")
		}
		cfg.RateLimitPerMinute = n
	}

	return cfg, nil
}

// parseOrigins は、カンマ区切りのオリジンの一覧を読む。前後の空白と空の要素は除く。
// ワイルドカード（`*`）や、パス・クエリなどを含むもの（末尾の / を含む）はエラーにする。
// オリジンは公開してよい値だが、他の変数と揃えて、エラーには変数名だけを含める。
func parseOrigins(v string) ([]string, error) {
	var origins []string
	for _, s := range strings.Split(v, ",") {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if !isOrigin(s) {
			return nil, fmt.Errorf("config: CORS_ALLOWED_ORIGINS must be a comma-separated list of origins like https://example.com (no wildcard, path or trailing slash)")
		}
		origins = append(origins, s)
	}
	return origins, nil
}

// isOrigin は、s がスキーム（http か https）とホスト（とポート）だけでできているかを返す。
func isOrigin(s string) bool {
	if strings.Contains(s, "*") {
		return false
	}
	u, err := url.Parse(s)
	if err != nil {
		return false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	return u.Host != "" && u.User == nil && u.Path == "" && u.RawQuery == "" &&
		u.Fragment == "" && !u.ForceQuery && !strings.HasSuffix(s, "#")
}

// parsePositive は、正の有限な数を読む。エラーには環境変数の名前だけを含める。
func parsePositive(name, v string) (float64, error) {
	f, err := strconv.ParseFloat(v, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f <= 0 {
		return 0, fmt.Errorf("config: %s must be a positive number", name)
	}
	return f, nil
}

func parseLogLevel(v string) (slog.Level, error) {
	switch strings.ToLower(v) {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return 0, fmt.Errorf("config: LOG_LEVEL must be one of debug, info, warn, error")
	}
}
