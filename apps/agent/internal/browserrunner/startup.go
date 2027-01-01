package browserrunner

import (
	"context"
	"errors"
	"fmt"
	"time"
)

var errBrowserStarting = errors.New("browser is starting")

type launchTraceKey struct{}

type browserStartup struct {
	done   chan struct{}
	cancel context.CancelFunc
	proc   *browserProcess
	conn   *cdpConn // to the page the task works in; set whenever proc is
	err    error
}

func (s *session) startingResult() map[string]any {
	return map[string]any{"session_id": s.cp.SessionID, "state": "starting", "browser_running": false, "retry_after_ms": 1000, "next_action": "Retry the same browser_runner_start request after one second, including task_id and any original start_url/settings. The existing launch continues; this call has not run a page action or submit."}
}

// The browser's existing 30s/60s startup allowance belongs to the session,
// not a single 40s Relay call. A response timeout must not kill and relaunch
// a cold browser. Only one launch may own this task/profile at a time.
func (s *session) awaitBrowserLaunch(ctx context.Context, exe string, hidden bool) (*browserProcess, *cdpConn, error) {
	if s.pendingLaunch == nil {
		launchCtx, cancel := context.WithCancel(context.WithValue(context.Background(), launchTraceKey{}, s.cp.SessionID))
		pending := &browserStartup{done: make(chan struct{}), cancel: cancel}
		s.pendingLaunch = pending
		s.starting.Store(true)
		profile := profilePath(s.cp.Profile)
		go func() {
			pending.proc, pending.conn, pending.err = s.bringUp(launchCtx, exe, profile, hidden)
			if pending.err != nil {
				s.starting.Store(false)
			}
			close(pending.done)
		}()
	}
	pending := s.pendingLaunch
	wait := s.m.launchWait
	if wait <= 0 {
		wait = 8 * time.Second
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-pending.done:
		s.pendingLaunch = nil
		s.starting.Store(false)
		pending.cancel()
		return pending.proc, pending.conn, pending.err
	case <-timer.C:
		return nil, nil, errBrowserStarting
	case <-ctx.Done():
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, nil, errBrowserStarting
		}
		return nil, nil, ctx.Err()
	case <-s.m.stop:
		s.cancelBrowserLaunch()
		return nil, nil, errors.New("Browser Runner has stopped.")
	}
}

// bringUp starts the browser and connects to its page. A browser that does not
// get that far is stopped.
func (s *session) bringUp(ctx context.Context, exe, profile string, hidden bool) (proc *browserProcess, conn *cdpConn, e error) {
	wait := startupWait(profile) // before the launch, which makes the profile a used one
	launch := s.m.launchBrowser
	if launch == nil {
		launch = launchBrowser
	}
	launchCtx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	e = s.startupStep("launch", func() (err error) {
		proc, err = launch(launchCtx, exe, profile, hidden)
		return err
	})
	if e == nil {
		e = launchCtx.Err()
	}
	if e == nil {
		conn, e = s.connectPage(ctx, proc, wait/2)
	}
	if e != nil && proc != nil {
		proc.stop()
		proc = nil
	}
	return proc, conn, e
}

// connectPage connects to the page the task works in. On a busy computer a
// browser that has just started can leave a question unanswered, so each one is
// asked again until limit is up or the browser exits.
func (s *session) connectPage(ctx context.Context, proc *browserProcess, limit time.Duration) (*cdpConn, error) {
	ctx, cancel := context.WithTimeoutCause(ctx, limit, fmt.Errorf("the browser started but did not open a page within %s: %w", limit, context.DeadlineExceeded))
	defer cancel()
	ctx, stop := proc.whileRunning(ctx)
	defer stop()
	for {
		var ws string
		if e := s.startupStep("pageTarget", func() (err error) {
			ws, err = proc.pageTarget(ctx)
			return err
		}); e != nil {
			return nil, e
		}
		var conn *cdpConn
		if s.startupStep("dialCDP", func() (err error) {
			conn, err = dialCDP(ctx, ws, s.pageEvent)
			return err
		}) == nil {
			return conn, nil
		}
		// Every round is logged, so a refusal is not repeated at once. When
		// ctx ends, pageTarget says why.
		waitTick(ctx, 500*time.Millisecond)
	}
}

func (s *session) cancelBrowserLaunch() {
	pending := s.pendingLaunch
	if pending == nil {
		return
	}
	pending.cancel()
	select {
	case <-pending.done:
		if pending.proc != nil {
			pending.conn.Close()
			pending.proc.stop()
		}
		s.pendingLaunch = nil
		s.starting.Store(false)
	case <-time.After(time.Second):
		// The worker checks cancellation and kills any newly created process
		// before publishing its result. Keep ownership until it acknowledges.
	}
}
