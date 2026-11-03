package config

import (
	"log/slog"
	"strings"
	"testing"
)

func envFrom(m map[string]string) func(string) string {
	return func(key string) string { return m[key] }
}

// validEnv は必須の環境変数だけを持つ環境。各テストはこれに変数を足して使う。
func validEnv() map[string]string {
	return map[string]string{"DATABASE_URL": "postgresql://user:pass@localhost:6543/postgres"}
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
}

func TestLoad_Invalid(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
	}{
		{"DATABASE_URLが未設定", map[string]string{"PORT": "8080"}},
		{"PORTが数値でない", map[string]string{"DATABASE_URL": "postgresql://h/db", "PORT": "abc"}},
		{"PORTが0", map[string]string{"DATABASE_URL": "postgresql://h/db", "PORT": "0"}},
		{"PORTが範囲外", map[string]string{"DATABASE_URL": "postgresql://h/db", "PORT": "65536"}},
		{"LOG_LEVELが不明", map[string]string{"DATABASE_URL": "postgresql://h/db", "LOG_LEVEL": "verbose"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := Load(envFrom(tt.env)); err == nil {
				t.Error("Load() error = nil, want error")
			}
		})
	}
}

func TestLoad_ErrorDoesNotContainDatabaseURL(t *testing.T) {
	// 他の値が不正で失敗しても、エラーに DATABASE_URL の値を含めない。
	const dbURL = "postgresql://user:s3cret@localhost:6543/postgres"
	_, err := Load(envFrom(map[string]string{"DATABASE_URL": dbURL, "PORT": "abc"}))
	if err == nil {
		t.Fatal("Load() error = nil, want error")
	}
	if strings.Contains(err.Error(), "s3cret") {
		t.Errorf("error %q contains the database password", err)
	}
}
