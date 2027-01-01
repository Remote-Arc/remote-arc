// Opening and closing a task's browser: starting or reattaching it, restoring the
// last page, and shutting it down.

package browserrunner

import (
	"context"
	"strings"
	"time"
)

// ensureLive starts or reattaches the browser, restoring the last page.
func (s *session) ensureLive(ctx context.Context) error {
	if s.live() {
		return nil
	}
	if s.pendingLaunch == nil {
		s.shutdownBrowser(false)
	}
	if s.cp.Browser == browserYourChrome {
		page, e := s.m.yourChrome().openTab(ctx, s, s.cp.YourTab)
		if e != nil {
			return e
		}
		s.conn = page
		s.cp.YourTab = page.target
	} else {
		exe, e := s.m.findBrowser()
		if e != nil {
			return e
		}
		delivered := s.cp.State == StateNeedsUser && (s.cp.AttentionShown || s.cp.AttentionDismissed)
		launchHidden := s.cp.Headless || delivered || !s.mayShowWindow()
		proc, conn, e := s.awaitBrowserLaunch(ctx, exe, launchHidden)
		if e != nil {
			return e
		}
		s.proc, s.conn = proc, s.followWindows(ctx, proc, conn)
		if !proc.attached && !s.cp.AttentionShown {
			// A new hidden window is minimized by the Agent on some desktops,
			// not by the user who saw a partial presentation before a crash.
			s.cp.AttentionPresented = false
		}
	}
	s.ev.Lock()
	s.worldCtx, s.mainFrame, s.href, s.openerHref = 0, "", "", ""
	s.frames = map[string]*frameInfo{}
	s.networkRequests = map[string]bool{}
	s.networkChanged = time.Now()
	s.activity = pageActivity{}
	s.ev.Unlock()
	s.snapFrames = nil
	if e := s.startupStep("setup", func() error { return s.setup(ctx) }); e != nil {
		s.shutdownBrowser(false)
		return e
	}
	if s.cp.recover(s.m.now()) {
		s.cp.receipt(s.m.now(), Receipt{Tool: "browser_runner_start", Outcome: "recovered", Detail: "an in-flight submit was interrupted; its effect is now unknown"})
	}
	// Task windows never take the user's focus; pages that check focus
	// still behave as in a focused window.
	_ = s.startupStep("setup.focus", func() error {
		return s.conn.Call(ctx, "Emulation.setFocusEmulationEnabled", map[string]any{"enabled": true}, nil)
	})
	if e := s.placeWindow(ctx); e != nil {
		return e
	}
	if s.cp.ResumeURL != "" && s.scope.Allows(s.cp.ResumeURL) && !strings.HasPrefix(s.currentHref(), "http") {
		// Reopening loads the page fresh: whatever was typed, chosen or
		// attached there before the restart is gone. Say so instead of
		// letting receipts suggest the form is still filled.
		if r := s.cp.lostInput(safeURL(s.cp.ResumeURL), s.m.now()); r != nil {
			s.cp.Reentry = r
		}
		_ = s.startupStep("navigate", func() error { _, err := s.navigate(ctx, s.cp.ResumeURL); return err })
	}
	if s.cp.State == StatePaused || s.cp.State == StateClosed {
		s.cp.State = StateActive
	}
	return nil
}

func (s *session) shutdownBrowser(markPaused bool) {
	s.cancelBrowserLaunch()
	s.ev.Lock()
	s.viewActive = false
	s.viewUntil = time.Time{}
	s.cancelViewCapture()
	s.ev.Unlock()
	if s.conn != nil {
		s.conn.Close()
		s.conn = nil
	}
	if s.proc != nil {
		s.proc.stop()
		s.proc = nil
	}
	if markPaused && s.cp.State == StateActive {
		s.cp.State = StatePaused
	}
}

func (s *session) currentHref() string {
	s.ev.Lock()
	defer s.ev.Unlock()
	return s.href
}

// flush copies event-side observations into the checkpoint and saves it.
func (s *session) flush() error {
	href := s.pageHref()
	s.ev.Lock()
	s.cp.Navigations += s.epoch - s.flushedEpoch
	s.flushedEpoch = s.epoch
	s.cp.Blocked = append(s.cp.Blocked, s.blocked...)
	s.blocked = nil
	if strings.HasPrefix(href, "http") {
		s.cp.ResumeURL = authResumeURL(href)
		s.cp.LastURL = safeURL(href)
	}
	s.ev.Unlock()
	return s.cp.save(s.m.now())
}

func (s *session) takeDialogs() []string {
	s.ev.Lock()
	defer s.ev.Unlock()
	d := s.dialogs
	s.dialogs = nil
	return d
}
