package callmeback

import (
	"log/slog"
	"runtime/debug"
)

// Recover, deferred at the top of one unit of background work (a claim, a
// cleanup round), stops a panic in it and logs it (LogPanic), so the
// server keeps running and the next unit still runs. HTTP handlers are
// covered by Fiber's recover middleware instead.
func Recover(logger *slog.Logger, work string) {
	if r := recover(); r != nil {
		LogPanic(logger, work, r)
	}
}

// LogPanic logs a recovered panic: its reason and the stack where it
// happened, to find and fix the bug. Call it from the deferred function
// that recovered, so the stack still holds the panic's frames.
func LogPanic(logger *slog.Logger, work string, reason any) {
	logger.Error("panic recovered", slog.String("work", work), slog.Any("panic", reason), slog.String("stack", string(debug.Stack())))
}
