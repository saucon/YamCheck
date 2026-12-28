// Package logger provides structured logging to standard error.
//
// Never pass file names, YAML content, parser messages or clipboard data to it:
// all of them can contain secrets.
package logger

import (
	"log/slog"
	"os"

	"github.com/google/wire"
)

// ProviderSet wires the logger.
var ProviderSet = wire.NewSet(NewLogger)

// NewLogger returns the application logger. It writes no files.
func NewLogger() *slog.Logger {
	return slog.New(slog.NewJSONHandler(os.Stderr, nil))
}
