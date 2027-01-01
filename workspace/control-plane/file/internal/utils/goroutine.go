// Goroutine panic boundary: every goroutine spawned by the binary runs
// through Go so a panic is logged as an error instead of terminating the
// process.
package utils

import (
	"log/slog"
	"runtime/debug"
)

// Recover runs fn and logs a recovered panic as an error (with stack).
// Use it inside long-lived loops where one failed iteration must not
// kill the worker goroutine.
func Recover(logger *slog.Logger, name string, fn func()) {
	if logger == nil {
		logger = slog.Default()
	}
	defer func() {
		if r := recover(); r != nil {
			logger.Error("panic recovered", "goroutine", name, "panic", r,
				"stack", string(debug.Stack()))
		}
	}()
	fn()
}

// Go starts fn in a new goroutine with panic recovery. Long-lived
// goroutines should wrap each iteration with Recover as well when one
// iteration's failure must not stop the loop.
func Go(logger *slog.Logger, name string, fn func()) {
	if logger == nil {
		logger = slog.Default()
	}
	go func() {
		Recover(logger, name, fn)
	}()
}
