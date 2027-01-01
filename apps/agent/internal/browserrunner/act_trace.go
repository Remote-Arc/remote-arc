package browserrunner

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"
)

// slowAct is how long one browser_runner_act may take before its phases are
// logged.
const slowAct = time.Second

// actTrace times the phases of one browser_runner_act, so a slow act says
// where its time went. Only phase names and durations are recorded, never
// refs, labels, values or URLs.
type actTrace struct {
	start, last time.Time
	phases      []string
	// waited is the time the Runner chose to wait (its pauses while
	// settling), as distinct from time spent waiting for the browser.
	waited time.Duration
}

type actTraceKey struct{}

func withActTrace(ctx context.Context) context.Context {
	now := time.Now()
	return context.WithValue(ctx, actTraceKey{}, &actTrace{start: now, last: now})
}

// tracePhase ends the current phase of the act traced in ctx, if any.
func tracePhase(ctx context.Context, phase string) {
	t, ok := ctx.Value(actTraceKey{}).(*actTrace)
	if !ok {
		return
	}
	now := time.Now()
	t.phases = append(t.phases, fmt.Sprintf("%s=%d", phase, now.Sub(t.last).Milliseconds()))
	t.last = now
}

// pause sleeps as part of a deliberate wait, counted in the act traced in
// ctx, if any.
func pause(ctx context.Context, d time.Duration) {
	time.Sleep(d)
	if t, ok := ctx.Value(actTraceKey{}).(*actTrace); ok {
		t.waited += d
	}
}

// actTraced, when set by a test, receives each finished act's trace.
var actTraced func(action string, t *actTrace)

// logSlowAct logs the phases of the act traced in ctx when it took longer
// than slowAct.
func logSlowAct(ctx context.Context, sessionID, action string) {
	t, ok := ctx.Value(actTraceKey{}).(*actTrace)
	if !ok {
		return
	}
	if took := time.Since(t.start); took >= slowAct {
		tracePhase(ctx, "rest")
		log.Printf("browser_runner_act session=%q action=%q elapsed_ms=%d waited_ms=%d phases_ms=%s", sessionID, action, took.Milliseconds(), t.waited.Milliseconds(), strings.Join(t.phases, ","))
	}
	if actTraced != nil {
		actTraced(action, t)
	}
}

// tracedJSClick clicks the element directly, without the mouse, and records
// why: the task window was minimized, or something covered the element.
func (s *session) tracedJSClick(ctx context.Context, frameID string, ref map[string]any, minimized bool) error {
	_, e := s.helperIn(ctx, frameID, "jsclick", ref, true)
	if minimized {
		tracePhase(ctx, "jsclick_minimized")
	} else {
		tracePhase(ctx, "jsclick_covered")
	}
	if s.closedOn(e) {
		return nil
	}
	return e
}

// closedOn reports whether e is the answer to a click or key on which the
// window the task is in closed, as a sign-in window does on its last button:
// the input reached it. The next call returns to the page that opened it.
func (s *session) closedOn(e error) bool {
	return (errors.Is(e, errClosing) || errors.Is(e, errClosed)) && s.windowClosed()
}
