// Package logging は、個人情報を出さないロガーを用意する。
//
// 何を出してよいかは docs/logging-and-errors.md に従う。
package logging

import (
	"io"
	"log/slog"
)

// New は、Cloud Logging が読める JSON 形式でログを出すロガーを返す。
// レベルは severity、本文は message というキーで出す。
// level に *slog.LevelVar を渡すと、ロガーを作ったあとで出力するレベルを変えられる。
func New(w io.Writer, level slog.Leveler) *slog.Logger {
	return slog.New(slog.NewJSONHandler(w, &slog.HandlerOptions{
		Level:       level,
		ReplaceAttr: replaceAttr,
	}))
}

func replaceAttr(groups []string, a slog.Attr) slog.Attr {
	if len(groups) > 0 {
		return a
	}
	switch a.Key {
	case slog.LevelKey:
		a.Key = "severity"
		if level, ok := a.Value.Any().(slog.Level); ok {
			a.Value = slog.StringValue(severity(level))
		}
	case slog.MessageKey:
		a.Key = "message"
	}
	return a
}

// severity は、slog のレベルを Cloud Logging の severity の名前に変える。
func severity(level slog.Level) string {
	switch {
	case level >= slog.LevelError:
		return "ERROR"
	case level >= slog.LevelWarn:
		return "WARNING"
	case level >= slog.LevelInfo:
		return "INFO"
	default:
		return "DEBUG"
	}
}
