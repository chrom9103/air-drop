package config

import (
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"
)

func envFrom(m map[string]string) func(string) string {
	return func(key string) string { return m[key] }
}

// validEnv は必須の環境変数だけを持つ環境。各テストはこれに変数を足したり消したりして使う。
func validEnv() map[string]string {
	return map[string]string{
		"DATABASE_URL":              "postgresql://user:pass@localhost:6543/postgres",
		"SUPABASE_URL":              "https://example.supabase.co",
		"SUPABASE_SERVICE_ROLE_KEY": "sb_secret_config-test-key",
		"INTERNAL_API_SECRET":       "config-test-internal-secret",
	}
}

// with は、validEnv の一部の値を上書きした環境を返す。値が "" のキーは消す（未設定にする）。
func with(overrides map[string]string) map[string]string {
	env := validEnv()
	for k, v := range overrides {
		if v == "" {
			delete(env, k)
			continue
		}
		env[k] = v
	}
	return env
}

func TestLoad_Defaults(t *testing.T) {
	cfg, err := Load(envFrom(validEnv()))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Port != 8080 {
		t.Errorf("Port = %d, want 8080", cfg.Port)
	}
	if cfg.LogLevel != slog.LevelInfo {
		t.Errorf("LogLevel = %v, want %v", cfg.LogLevel, slog.LevelInfo)
	}
	if cfg.InternalAPISecret != "config-test-internal-secret" {
		t.Error("InternalAPISecret is not loaded from INTERNAL_API_SECRET")
	}
}

func TestLoad_FromEnv(t *testing.T) {
	env := validEnv()
	env["PORT"] = "9000"
	env["LOG_LEVEL"] = "DEBUG"
	cfg, err := Load(envFrom(env))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Port != 9000 {
		t.Errorf("Port = %d, want 9000", cfg.Port)
	}
	if cfg.LogLevel != slog.LevelDebug {
		t.Errorf("LogLevel = %v, want %v", cfg.LogLevel, slog.LevelDebug)
	}
	if cfg.DatabaseURL != env["DATABASE_URL"] {
		t.Errorf("DatabaseURL = %q, want %q", cfg.DatabaseURL, env["DATABASE_URL"])
	}
	if cfg.SupabaseURL != env["SUPABASE_URL"] {
		t.Errorf("SupabaseURL = %q, want %q", cfg.SupabaseURL, env["SUPABASE_URL"])
	}
}

// TestLoad_SupabaseURLTrailingSlash は、末尾の / を取り除くことを確かめる。
// 取り除かないと、<URL>/auth/v1 を組み立てたときに // になり、iss の確認に失敗する。
func TestLoad_SupabaseURLTrailingSlash(t *testing.T) {
	cfg, err := Load(envFrom(with(map[string]string{"SUPABASE_URL": "https://example.supabase.co/"})))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.SupabaseURL != "https://example.supabase.co" {
		t.Errorf("SupabaseURL = %q, want without trailing slash", cfg.SupabaseURL)
	}
}

// TestLoad_Invalid は、正しい環境から1つの値だけを不正にして、エラーになることを確かめる。
func TestLoad_Invalid(t *testing.T) {
	tests := []struct {
		name      string
		overrides map[string]string
	}{
		{"DATABASE_URLが未設定", map[string]string{"DATABASE_URL": ""}},
		{"SUPABASE_URLが未設定", map[string]string{"SUPABASE_URL": ""}},
		{"SUPABASE_URLがhttp", map[string]string{"SUPABASE_URL": "http://example.supabase.co"}},
		{"PORTが数値でない", map[string]string{"PORT": "abc"}},
		{"PORTが0", map[string]string{"PORT": "0"}},
		{"PORTが範囲外", map[string]string{"PORT": "65536"}},
		{"LOG_LEVELが不明", map[string]string{"LOG_LEVEL": "verbose"}},
		{"SUPABASE_SERVICE_ROLE_KEYが未設定", map[string]string{"SUPABASE_SERVICE_ROLE_KEY": ""}},
		{"INTERNAL_API_SECRETが未設定", map[string]string{"INTERNAL_API_SECRET": ""}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := Load(envFrom(with(tt.overrides))); err == nil {
				t.Error("Load() error = nil, want error")
			}
		})
	}
}

func TestLoad_ErrorDoesNotContainDatabaseURL(t *testing.T) {
	// 他の値が不正で失敗しても、エラーに DATABASE_URL の値を含めない。
	const dbURL = "postgresql://user:s3cret@localhost:6543/postgres"
	_, err := Load(envFrom(with(map[string]string{"DATABASE_URL": dbURL, "PORT": "abc"})))
	if err == nil {
		t.Fatal("Load() error = nil, want error")
	}
	if strings.Contains(err.Error(), "s3cret") {
		t.Errorf("error %q contains the database password", err)
	}
}

func TestLoad_LocationDefaults(t *testing.T) {
	cfg, err := Load(envFrom(validEnv()))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.LocationMaxAccuracyM != 50 {
		t.Errorf("LocationMaxAccuracyM = %v, want 50", cfg.LocationMaxAccuracyM)
	}
	if cfg.LocationMaxSpeedMPS != 10 {
		t.Errorf("LocationMaxSpeedMPS = %v, want 10", cfg.LocationMaxSpeedMPS)
	}
	if cfg.LocationBlurRadiusM != 5 {
		t.Errorf("LocationBlurRadiusM = %v, want 5", cfg.LocationBlurRadiusM)
	}
}

func TestLoad_LocationFromEnv(t *testing.T) {
	cfg, err := Load(envFrom(with(map[string]string{
		"LOCATION_MAX_ACCURACY_M": "35.5",
		"LOCATION_MAX_SPEED_MPS":  "8",
		"LOCATION_BLUR_RADIUS_M":  "2.5",
	})))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.LocationMaxAccuracyM != 35.5 {
		t.Errorf("LocationMaxAccuracyM = %v, want 35.5", cfg.LocationMaxAccuracyM)
	}
	if cfg.LocationMaxSpeedMPS != 8 {
		t.Errorf("LocationMaxSpeedMPS = %v, want 8", cfg.LocationMaxSpeedMPS)
	}
	if cfg.LocationBlurRadiusM != 2.5 {
		t.Errorf("LocationBlurRadiusM = %v, want 2.5", cfg.LocationBlurRadiusM)
	}
}

func TestLoad_LocationInvalid(t *testing.T) {
	for _, name := range []string{"LOCATION_MAX_ACCURACY_M", "LOCATION_MAX_SPEED_MPS", "LOCATION_BLUR_RADIUS_M"} {
		for _, v := range []string{"abc", "0", "-1", "NaN", "Inf"} {
			t.Run(name+"="+v, func(t *testing.T) {
				_, err := Load(envFrom(with(map[string]string{name: v})))
				if err == nil {
					t.Fatal("Load() error = nil, want error")
				}
				if !strings.Contains(err.Error(), name) {
					t.Errorf("error %q does not name %s", err, name)
				}
				if strings.Contains(err.Error(), v) {
					t.Errorf("error %q contains the value %q", err, v)
				}
			})
		}
	}
}

// TestLoad_LocationBlurRadiusMax は、ぼかす幅が上限（location.MaxBlurRadiusM）を超えたら起動を止めることを確かめる。
func TestLoad_LocationBlurRadiusMax(t *testing.T) {
	cfg, err := Load(envFrom(with(map[string]string{"LOCATION_BLUR_RADIUS_M": "10"})))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.LocationBlurRadiusM != 10 {
		t.Errorf("LocationBlurRadiusM = %v, want 10", cfg.LocationBlurRadiusM)
	}
	for _, v := range []string{"10.5", "20", "5000", "1e9"} {
		t.Run(v, func(t *testing.T) {
			_, err := Load(envFrom(with(map[string]string{"LOCATION_BLUR_RADIUS_M": v})))
			if err == nil {
				t.Fatal("Load() error = nil, want error")
			}
			if !strings.Contains(err.Error(), "LOCATION_BLUR_RADIUS_M") {
				t.Errorf("error %q does not name LOCATION_BLUR_RADIUS_M", err)
			}
		})
	}
}

func TestLoad_CORSAllowedOrigins(t *testing.T) {
	tests := []struct {
		name string
		v    string
		want []string
	}{
		{"未設定", "", nil},
		{"1つ", "http://localhost:3000", []string{"http://localhost:3000"}},
		{"複数と空白と空の要素", " https://a.example.workers.dev , ,http://localhost:3000,", []string{"https://a.example.workers.dev", "http://localhost:3000"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfg, err := Load(envFrom(with(map[string]string{"CORS_ALLOWED_ORIGINS": tt.v})))
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			if !slices.Equal(cfg.CORSAllowedOrigins, tt.want) {
				t.Errorf("CORSAllowedOrigins = %q, want %q", cfg.CORSAllowedOrigins, tt.want)
			}
		})
	}
}

// TestLoad_CORSAllowedOriginsInvalid は、オリジンでない値やワイルドカードで起動しないことを確かめる。
// *.workers.dev 全体を許すと、他人のワーカーからも呼べてしまう（docs/backend.md）。
func TestLoad_CORSAllowedOriginsInvalid(t *testing.T) {
	for _, v := range []string{
		"*",
		"https://*.workers.dev",
		"https://a.example.workers.dev/",
		"https://a.example.workers.dev/path",
		"https://a.example.workers.dev?q=1",
		"https://a.example.workers.dev#x",
		"https://user@a.example.workers.dev",
		"a.example.workers.dev",
		"ftp://a.example.workers.dev",
		"http://localhost:3000,https://*.workers.dev",
	} {
		t.Run(v, func(t *testing.T) {
			_, err := Load(envFrom(with(map[string]string{"CORS_ALLOWED_ORIGINS": v})))
			if err == nil {
				t.Fatal("Load() error = nil, want error")
			}
			if !strings.Contains(err.Error(), "CORS_ALLOWED_ORIGINS") {
				t.Errorf("error %q does not name CORS_ALLOWED_ORIGINS", err)
			}
		})
	}
}

func TestLoad_RateLimitPerMinute(t *testing.T) {
	cfg, err := Load(envFrom(validEnv()))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.RateLimitPerMinute != 60 {
		t.Errorf("RateLimitPerMinute = %d, want 60", cfg.RateLimitPerMinute)
	}

	cfg, err = Load(envFrom(with(map[string]string{"RATE_LIMIT_PER_MINUTE": "120"})))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.RateLimitPerMinute != 120 {
		t.Errorf("RateLimitPerMinute = %d, want 120", cfg.RateLimitPerMinute)
	}
}

func TestLoad_RateLimitPerMinuteInvalid(t *testing.T) {
	for _, v := range []string{"abc", "0", "-1", "1.5"} {
		t.Run(v, func(t *testing.T) {
			_, err := Load(envFrom(with(map[string]string{"RATE_LIMIT_PER_MINUTE": v})))
			if err == nil {
				t.Fatal("Load() error = nil, want error")
			}
			if !strings.Contains(err.Error(), "RATE_LIMIT_PER_MINUTE") {
				t.Errorf("error %q does not name RATE_LIMIT_PER_MINUTE", err)
			}
		})
	}
}

func TestLoad_SupabaseServiceRoleKey(t *testing.T) {
	cfg, err := Load(envFrom(validEnv()))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.SupabaseServiceRoleKey != "sb_secret_config-test-key" {
		t.Error("SupabaseServiceRoleKey に SUPABASE_SERVICE_ROLE_KEY の値が入っていません")
	}
}

// 新しい形式の secret key（sb_secret_…）でなければ起動しない。エラーにはキーの値を含めない。
func TestLoad_SupabaseServiceRoleKeyInvalid(t *testing.T) {
	tests := map[string]string{
		"プレースホルダー":    "hoge-s3cret",
		"従来の JWT":     "eyJhbGciOiJIUzI1NiJ9.eyJyb2xlIjoic2VydmljZV9yb2xlIn0.s3cret",
		"公開キー":        "sb_publishable_s3cret",
		"接頭辞だけ":       "sb_secret_",
		"接頭辞の前に空白がある": " sb_secret_s3cret",
	}
	for name, v := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := Load(envFrom(with(map[string]string{"SUPABASE_SERVICE_ROLE_KEY": v})))
			if err == nil {
				t.Fatal("Load() error = nil, want error")
			}
			if !strings.Contains(err.Error(), "SUPABASE_SERVICE_ROLE_KEY") {
				t.Errorf("error %q does not name SUPABASE_SERVICE_ROLE_KEY", err)
			}
			if strings.Contains(err.Error(), "s3cret") {
				t.Errorf("error %q contains the key", err)
			}
		})
	}
}

func TestLoad_StorageSignedURLTTL(t *testing.T) {
	cfg, err := Load(envFrom(validEnv()))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.StorageSignedURLTTL != 10*time.Minute {
		t.Errorf("StorageSignedURLTTL = %v, want 10m", cfg.StorageSignedURLTTL)
	}

	cfg, err = Load(envFrom(with(map[string]string{"STORAGE_SIGNED_URL_TTL_SECONDS": "300"})))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.StorageSignedURLTTL != 5*time.Minute {
		t.Errorf("StorageSignedURLTTL = %v, want 5m", cfg.StorageSignedURLTTL)
	}
}

func TestLoad_StorageSignedURLTTLInvalid(t *testing.T) {
	for _, v := range []string{"abc", "0", "-1", "1.5", "10m"} {
		t.Run(v, func(t *testing.T) {
			_, err := Load(envFrom(with(map[string]string{"STORAGE_SIGNED_URL_TTL_SECONDS": v})))
			if err == nil {
				t.Fatal("Load() error = nil, want error")
			}
			if !strings.Contains(err.Error(), "STORAGE_SIGNED_URL_TTL_SECONDS") {
				t.Errorf("error %q does not name STORAGE_SIGNED_URL_TTL_SECONDS", err)
			}
		})
	}
}
