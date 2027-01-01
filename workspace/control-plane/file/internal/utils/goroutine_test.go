package utils_test

import (
	"context"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/pointflick/control-plane/internal/utils"
)

type captureHandler struct {
	mu    sync.Mutex
	recs  []slog.Record
	notif chan struct{}
}

func (h *captureHandler) Enabled(context.Context, slog.Level) bool { return true }

func (h *captureHandler) Handle(_ context.Context, r slog.Record) error {
	h.mu.Lock()
	h.recs = append(h.recs, r.Clone())
	h.mu.Unlock()
	select {
	case h.notif <- struct{}{}:
	default:
	}
	return nil
}

func (h *captureHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h *captureHandler) WithGroup(string) slog.Handler      { return h }

func (h *captureHandler) records() []slog.Record {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]slog.Record(nil), h.recs...)
}

func TestGoRecoversPanicAndLogsError(t *testing.T) {
	h := &captureHandler{notif: make(chan struct{}, 1)}
	logger := slog.New(h)
	utils.Go(logger, "test-worker", func() { panic("boom") })
	select {
	case <-h.notif:
	case <-time.After(2 * time.Second):
		t.Fatal("panic was not logged")
	}
	recs := h.records()
	if len(recs) != 1 {
		t.Fatalf("got %d log records want 1", len(recs))
	}
	if recs[0].Level != slog.LevelError {
		t.Fatalf("level %v want error", recs[0].Level)
	}
	if recs[0].Message != "panic recovered" {
		t.Fatalf("message %q", recs[0].Message)
	}
	var goroutine, panicVal string
	recs[0].Attrs(func(a slog.Attr) bool {
		switch a.Key {
		case "goroutine":
			goroutine = a.Value.String()
		case "panic":
			panicVal = a.Value.String()
		}
		return true
	})
	if goroutine != "test-worker" || panicVal != "boom" {
		t.Fatalf("attrs goroutine=%q panic=%q", goroutine, panicVal)
	}
}

func TestGoRunsFunction(t *testing.T) {
	done := make(chan struct{})
	utils.Go(slog.Default(), "ok-worker", func() { close(done) })
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("goroutine did not run")
	}
}

func TestRecoverKeepsCallerAlive(t *testing.T) {
	h := &captureHandler{notif: make(chan struct{}, 1)}
	logger := slog.New(h)
	utils.Recover(logger, "tick", func() { panic("tick boom") })
	if len(h.records()) != 1 {
		t.Fatalf("got %d log records want 1", len(h.records()))
	}
}
