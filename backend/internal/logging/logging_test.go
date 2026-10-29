package logging

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"testing"
)

func TestNew_CloudLoggingKeys(t *testing.T) {
	tests := []struct {
		level slog.Level
		want  string
	}{
		{slog.LevelDebug, "DEBUG"},
		{slog.LevelInfo, "INFO"},
		{slog.LevelWarn, "WARNING"},
		{slog.LevelError, "ERROR"},
	}
	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			var buf bytes.Buffer
			New(&buf, slog.LevelDebug).Log(t.Context(), tt.level, "hello")

			var got map[string]any
			if err := json.Unmarshal(buf.Bytes(), &got); err != nil {
				t.Fatalf("log line is not JSON: %q", buf.String())
			}
			if got["severity"] != tt.want {
				t.Errorf("severity = %v, want %v", got["severity"], tt.want)
			}
			if got["message"] != "hello" {
				t.Errorf("message = %v, want hello", got["message"])
			}
			if _, ok := got["level"]; ok {
				t.Error("level key should be renamed to severity")
			}
		})
	}
}

func TestNew_FiltersByLevel(t *testing.T) {
	var buf bytes.Buffer
	logger := New(&buf, slog.LevelWarn)
	logger.Info("ignored")
	if buf.Len() != 0 {
		t.Errorf("info log was written at warn level: %q", buf.String())
	}
}
