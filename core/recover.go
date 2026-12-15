package core

import (
	"log/slog"
)

// Recover logs a recovered panic. Use it as `defer core.Recover()`.
func Recover() {
	if r := recover(); r != nil {
		slog.Error("recovered from panic", slog.Any("panic", r))
	}
}
