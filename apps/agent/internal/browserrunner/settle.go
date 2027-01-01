package browserrunner

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// navWindowLong is how long a navigation may take to begin after an action
// that is expected to navigate (a link, a submit, a declared navigation).
const navWindowLong = 2500 * time.Millisecond

// settlePlan says how long to wait after an action, by what the action can
// do. Waits end as soon as the page is still; the durations are upper bounds.
type settlePlan struct {
	// expectNav: the action may navigate, so absence of change is not taken
	// as done until navWindow has passed.
	expectNav bool
	// navWindow is how long a document navigation may take to begin.
	navWindow time.Duration
	// minWait is the least time given for the action to take effect.
	minWait time.Duration
	// quiet is how long the DOM must be unchanged with no request the
	// action started still running.
	quiet time.Duration
	// noisyAfter stops waiting for the DOM to be still on pages that never
	// are (tickers, animations) once no request is outstanding.
	noisyAfter time.Duration
	// limit bounds the wait for outstanding requests.
	limit time.Duration
	// pastBusy: what was already changing before the step (a clock, a
	// counter) does not keep the wait going. Only for steps that change the
	// current view: a page can navigate late without showing it, and what
	// keeps changing tells nothing of that.
	pastBusy bool
}

var (
	// fill, select, check: the field updates synchronously; a change handler
	// may still validate, reveal fields or submit a GET form.
	settleField = settlePlan{navWindow: 100 * time.Millisecond, minWait: 60 * time.Millisecond, quiet: 60 * time.Millisecond, noisyAfter: 400 * time.Millisecond, limit: 2 * time.Second}
	// between the fields of one fill_form call.
	settleStep = settlePlan{navWindow: 50 * time.Millisecond, minWait: 20 * time.Millisecond, quiet: 40 * time.Millisecond, noisyAfter: 250 * time.Millisecond, limit: 1500 * time.Millisecond}
	// a click or key on something that does not navigate (radio, option,
	// tab, menu, dropdown toggle): wait for what it opens to render.
	settleToggle = settlePlan{navWindow: 200 * time.Millisecond, minWait: 150 * time.Millisecond, quiet: 100 * time.Millisecond, noisyAfter: time.Second, limit: 4 * time.Second}
	// a choice, tab, menu or toggle (view_only).
	settleView = settlePlan{navWindow: 200 * time.Millisecond, minWait: 150 * time.Millisecond, quiet: 100 * time.Millisecond, noisyAfter: time.Second, limit: 4 * time.Second, pastBusy: true}
	// links, Next/Continue and declared navigations.
	settleNav = settlePlan{expectNav: true, navWindow: navWindowLong, minWait: 400 * time.Millisecond, quiet: 150 * time.Millisecond, noisyAfter: navWindowLong, limit: 10 * time.Second}
	// submits: same, with more time for a confirmation page to begin loading.
	settleSubmit = settlePlan{expectNav: true, navWindow: navWindowLong, minWait: 1200 * time.Millisecond, quiet: 200 * time.Millisecond, noisyAfter: navWindowLong, limit: 15 * time.Second}
	// uploads: a form may read the file (resume parsing) and fill fields.
	settleUpload = settlePlan{navWindow: 100 * time.Millisecond, minWait: 150 * time.Millisecond, quiet: 200 * time.Millisecond, noisyAfter: time.Second, limit: 8 * time.Second}
)

// actPlan picks how long to wait after one act from what it can do.
func actPlan(action, key, effect string, mayNavigate, viewOnly bool) settlePlan {
	activates := action == "click" || (action == "press" && (key == "Enter" || key == "Space"))
	switch {
	case effect == "submit":
		return settleSubmit
	case effect == "navigation", activates && mayNavigate:
		return settleNav
	case (action == "click" || action == "press") && viewOnly:
		return settleView
	case action == "click" || action == "press":
		return settleToggle
	default:
		return settleField
	}
}

// domState reports how long the DOM of a frame ("" for the page) has been
// unchanged and how many changes it has seen.
func (s *session) domState(ctx context.Context, frameID string) (idle time.Duration, changes int, ok bool) {
	q, ok := s.quietState(ctx, frameID, false)
	return q.idle, q.changes, ok
}

// domMark is domState for the moment before a step: from then on, what was
// already changing is left out of outside (quiet.js).
func (s *session) domMark(ctx context.Context, frameID string) (changes int) {
	q, _ := s.quietState(ctx, frameID, true)
	return q.changes
}

// quietView is what quiet.js says about a frame. outside is how long nothing
// changed that was not already changing when the step began.
type quietView struct {
	idle, outside time.Duration
	changes       int
}

func (s *session) quietState(ctx context.Context, frameID string, mark bool) (quietView, bool) {
	var args map[string]any
	if mark {
		args = map[string]any{"mark": true}
	}
	r, e := s.helperIn(ctx, frameID, "quiet", args, true)
	if e != nil {
		return quietView{}, false
	}
	var q struct {
		Idle    float64 `json:"idle"`
		Outside float64 `json:"outside"`
		Changes int     `json:"changes"`
		Content int     `json:"content"`
	}
	if json.Unmarshal(r.Result.Value, &q) != nil {
		return quietView{}, false
	}
	if frameID == "" {
		s.ev.Lock()
		s.activity.content = q.Content
		s.ev.Unlock()
	}
	return quietView{
		idle:    time.Duration(q.Idle) * time.Millisecond,
		outside: time.Duration(q.Outside) * time.Millisecond,
		changes: q.Changes,
	}, true
}

// stepView tells one page of a form from the next: its field names and
// headings, never values.
type stepView struct {
	Fields   string   `json:"fields"`
	Headings []string `json:"headings"`
	Title    string   `json:"title"`
	ok       bool
}

func (s *session) stepState(ctx context.Context) stepView {
	var v stepView
	if r, e := s.helper(ctx, "step_state", nil, true); e == nil && json.Unmarshal(r.Result.Value, &v) == nil {
		v.ok = true
	}
	return v
}

// evidence names the page a step led to: its first new heading, else its
// first heading, else its title.
func (v stepView) evidence(prev stepView) string {
	seen := map[string]bool{}
	for _, h := range prev.Headings {
		seen[h] = true
	}
	for _, h := range v.Headings {
		if !seen[h] {
			return h
		}
	}
	if len(v.Headings) > 0 {
		return v.Headings[0]
	}
	return v.Title
}

// pending counts the page's data requests started since t that are still
// running. Requests open for over 20 s (long polling, streams) are ignored.
func (s *session) pending(t time.Time) (open int, any bool) {
	s.ev.Lock()
	defer s.ev.Unlock()
	now := time.Now()
	for id, at := range s.requests {
		if now.Sub(at) > 20*time.Second {
			delete(s.requests, id)
			continue
		}
		if !at.Before(t) {
			open++
		}
	}
	return open, !s.lastRequest.Before(t)
}

// settle waits after an action until the page has taken it in: a document
// load is followed to the end; otherwise it returns once requests the action
// started are done and the DOM is still, within the plan's bounds. A
// navigation that begins after it returns is caught by the next call
// (STALE_REF), never acted through. It reports whether the document changed.
func (s *session) settle(ctx context.Context, mark navMark, frameID string, domBefore int, p settlePlan) bool {
	start := time.Now()
	// why names the condition that ended the wait, for a slow act's trace.
	why, polls, unreadable, slowest := "gone", 0, 0, time.Duration(0)
	defer func() {
		tracePhase(ctx, fmt.Sprintf("settle_%s_polls%d_unreadable%d_slowestpoll%d", why, polls, unreadable, slowest.Milliseconds()))
	}()
	for {
		if ctx.Err() != nil || !s.live() {
			return false
		}
		elapsed := time.Since(start)
		s.ev.Lock()
		committed := s.epoch != mark.epoch
		loadStarted := s.loads != mark.loads
		routed := s.routes != mark.routes
		s.ev.Unlock()
		if committed {
			why = "document"
			return s.waitSettled(ctx, mark, p.navWindow)
		}
		// The step opened a window (a sign-in): the next call works in it,
		// so there is no navigation of this page left to wait for.
		if s.windowsSettled() != mark.windows {
			why = "window"
			return false
		}
		if loadStarted && !routed {
			if s.waitSettled(ctx, mark, p.navWindow) {
				why = "document"
				return true
			}
			// The load ended without a new document. Unless it was a
			// same-document navigation (pushState), it was blocked or a
			// download, and the page is as it was.
			s.ev.Lock()
			routed = s.routes != mark.routes
			s.ev.Unlock()
			if !routed {
				why = "load_ended"
				return false
			}
		}
		open, requested := s.pending(mark.at)
		if elapsed >= p.minWait {
			asked := time.Now()
			q, ok := s.quietState(ctx, frameID, false)
			polls++
			slowest = max(slowest, time.Since(asked))
			if !ok {
				unreadable++
				// The window the step was in has closed, or the page has
				// stayed unreadable for the whole wait.
				if s.windowClosed() || elapsed >= p.limit {
					why = "unreadable"
					return false
				}
				// The document went away under us: a navigation is starting.
				pause(ctx, 40*time.Millisecond)
				continue
			}
			idle := q.idle
			if p.pastBusy {
				idle = q.outside
			}
			still := open == 0 && idle >= p.quiet
			happened := routed || requested || q.changes != domBefore
			if still && (!p.expectNav || happened || elapsed >= p.navWindow) {
				why = "still"
				return false
			}
			if open == 0 && elapsed >= p.noisyAfter && (!p.expectNav || elapsed >= p.navWindow) {
				why = "noisy"
				return false
			}
		}
		if elapsed >= p.limit {
			why = fmt.Sprintf("limit_open%d", open)
			return false
		}
		pause(ctx, 30*time.Millisecond)
	}
}

// waitSettled waits for a navigation that may follow an action, then for the
// document to finish loading. navWindow is how long a navigation may take to
// begin.
func (s *session) waitSettled(ctx context.Context, mark navMark, navWindow time.Duration) bool {
	start := time.Now()
	navigated := false
	for time.Since(start) < 20*time.Second {
		if ctx.Err() != nil || !s.live() {
			return navigated
		}
		s.ev.Lock()
		navigated = s.epoch != mark.epoch
		started := navigated || s.loads != mark.loads
		loading := s.loading
		routed := s.routes != mark.routes
		s.ev.Unlock()
		// A same-document navigation (pushState, hash) also reports loading;
		// it leaves no document to wait for.
		if started && !navigated && !loading && routed {
			return false
		}
		// A load that started (even one later blocked by scope) is followed
		// to the end; only a page that never began loading times out early.
		if !started && time.Since(start) > navWindow {
			return false
		}
		if started && !navigated && !loading && time.Since(start) > navWindow {
			return false
		}
		if navigated && !loading {
			r, e := s.helper(ctx, "probe", nil, true)
			if e == nil {
				var p struct {
					Ready string `json:"ready"`
				}
				_ = json.Unmarshal(r.Result.Value, &p)
				if p.Ready == "complete" || (p.Ready == "interactive" && time.Since(start) > 8*time.Second) {
					pause(ctx, 150*time.Millisecond)
					return true
				}
			}
		}
		pause(ctx, 100*time.Millisecond)
	}
	return navigated
}

// settleEffect records what the page itself shows after a submit click on
// the top-level page. If nothing left the page (no request of any kind, no
// navigation), the effect stays unverified but is marked nothing_sent: the
// same key may be clicked again for as long as that stays true. It is never
// marked not sent, because a step the click opened (a CAPTCHA challenge, a
// confirmation) may still send it. If a form step was sent and the next step
// opened (its fields differ), the step is confirmed with the new page's
// heading. Everything else stays for the caller to confirm. Clicks inside
// embedded frames are not settled here: their requests are not observed.
func (s *session) settleEffect(ctx context.Context, eff *Effect, mark navMark, navigated bool, frameID string, before stepView) {
	if frameID != "" {
		return
	}
	s.ev.Lock()
	moved := s.loads != mark.loads || s.routes != mark.routes || s.epoch != mark.epoch
	s.ev.Unlock()
	if _, sent := s.pending(mark.at); !navigated && !moved && !sent {
		eff.NothingSent = true
		if s.unsent == nil {
			s.unsent = map[string]navMark{}
		}
		s.unsent[eff.Key] = mark
		return
	}
	if eff.Kind != "step" || !before.ok {
		return
	}
	if after := s.stepState(ctx); after.ok && after.Fields != before.Fields {
		eff.Status, eff.SettledBy, eff.Evidence = EffectConfirmed, "runner", clip(after.evidence(before), 300)
	}
}

// stillUnsent reports whether a submit that sent nothing at its click has
// still sent nothing: no request has left the page and it has not navigated
// since. Only this session's observation counts; after a restart the answer
// is no, and the submit is treated as possibly sent.
func (s *session) stillUnsent(e *Effect) bool {
	if s.cp.State == StateNeedsUser || !e.NothingSent || e.Status != EffectUnverified {
		return false
	}
	m, ok := s.unsent[e.Key]
	if !ok {
		return false
	}
	s.ev.Lock()
	moved := s.loads != m.loads || s.routes != m.routes || s.epoch != m.epoch
	s.ev.Unlock()
	if moved {
		return false
	}
	_, sent := s.pending(m.at)
	return !sent
}
