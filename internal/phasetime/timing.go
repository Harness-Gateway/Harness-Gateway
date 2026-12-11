// Package phasetime records opt-in completion phase durations.
package phasetime

import (
	"context"
	"time"
)

type contextKey struct{}

type Timing struct {
	durations           map[string]time.Duration
	submission, cleanup time.Time
}

func WithContext(ctx context.Context) (context.Context, *Timing) {
	timing := &Timing{durations: make(map[string]time.Duration)}
	return context.WithValue(ctx, contextKey{}, timing), timing
}

// FromContext returns nil when phase timing is disabled. A completion owns
// its Timing and records all milestones on the request goroutine.
func FromContext(ctx context.Context) *Timing {
	timing, _ := ctx.Value(contextKey{}).(*Timing)
	return timing
}

func (t *Timing) Begin(name string) func() {
	if t == nil {
		return func() {}
	}
	started := time.Now()
	return func() { t.durations[name] = time.Since(started) }
}

func (t *Timing) Submitted() {
	if t != nil {
		t.submission = time.Now()
	}
}

func (t *Timing) FirstText() {
	if t != nil && !t.submission.IsZero() {
		t.durations["submission_to_first_text"] = time.Since(t.submission)
	}
}

func (t *Timing) StartCleanup() {
	if t != nil && t.cleanup.IsZero() {
		t.cleanup = time.Now()
	}
}

func (t *Timing) FinishCleanup() {
	if t != nil && !t.cleanup.IsZero() {
		t.durations["cleanup"] = time.Since(t.cleanup)
	}
}

func (t *Timing) Durations() map[string]time.Duration {
	if t == nil {
		return nil
	}
	return t.durations
}
