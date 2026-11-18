// Package config は、環境変数からサーバーの設定を読み込む。
package config

import (
	"fmt"
	"log/slog"
	"math"
	"strconv"
	"strings"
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
	// LocationMaxAccuracyM は、位置の確認で受け付ける誤差の上限（m）。
	LocationMaxAccuracyM float64
	// LocationMaxSpeedMPS は、位置の確認で受け付ける移動速度の上限（m/s）。
	LocationMaxSpeedMPS float64
}

const (
	defaultPort     = 8080
	defaultLogLevel = slog.LevelInfo
	// 位置の確認のしきい値は仮の値。QA-01 の実測から DEC-06 で決め、環境変数で差し替える。
	defaultLocationMaxAccuracyM = 50
	defaultLocationMaxSpeedMPS  = 10
)

// Load は環境変数から設定を読み込む。getenv には os.Getenv を渡す（テストでは差し替える）。
// 値が不正なときはエラーを返す。エラーには環境変数の名前だけを含め、値は含めない。
func Load(getenv func(string) string) (Config, error) {
	cfg := Config{
		Port:                 defaultPort,
		LogLevel:             defaultLogLevel,
		LocationMaxAccuracyM: defaultLocationMaxAccuracyM,
		LocationMaxSpeedMPS:  defaultLocationMaxSpeedMPS,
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

	return cfg, nil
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
