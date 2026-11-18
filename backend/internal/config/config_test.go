package config

import (
	"log/slog"
	"strings"
	"testing"
)

func envFrom(m map[string]string) func(string) string {
	return func(key string) string { return m[key] }
}

// validEnv は必須の環境変数だけを持つ環境。各テストはこれに変数を足したり消したりして使う。
func validEnv() map[string]string {
	return map[string]string{
		"DATABASE_URL": "postgresql://user:pass@localhost:6543/postgres",
		"SUPABASE_URL": "https://example.supabase.co",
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
}

func TestLoad_LocationFromEnv(t *testing.T) {
	cfg, err := Load(envFrom(with(map[string]string{
		"LOCATION_MAX_ACCURACY_M": "35.5",
		"LOCATION_MAX_SPEED_MPS":  "8",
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
}

func TestLoad_LocationInvalid(t *testing.T) {
	for _, name := range []string{"LOCATION_MAX_ACCURACY_M", "LOCATION_MAX_SPEED_MPS"} {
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
