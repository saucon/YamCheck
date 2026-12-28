package logger

import (
	"context"
	"log/slog"
	"testing"
)

func TestNewLoggerLogsInfoButNotDebug(t *testing.T) {
	l := NewLogger()
	if !l.Enabled(context.Background(), slog.LevelInfo) || l.Enabled(context.Background(), slog.LevelDebug) {
		t.Fatal("wrong level")
	}
}
