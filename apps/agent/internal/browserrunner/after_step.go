package browserrunner

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

const (
	// lookFor is how long after a submit or a page change a CAPTCHA, code or
	// password request is looked for. Some come up a second or two later.
	lookFor = 3500 * time.Millisecond
	// lookEvery is how often the page is scanned for one meanwhile.
	lookEvery = 500 * time.Millisecond
)

// afterStep says what was done to the page before looking at it again.
type afterStep struct {
	mark navMark
	// sends: a submit or a sign-in step, which a site may answer with a check.
	sends bool
	// framed: done inside an embedded form, whose requests and changes are
	// not followed closely enough to tell when it has finished.
	framed bool
	// key is the submit's idempotency_key, if it is one.
	key string
}

// lateWatch is the look-out kept for the rest of lookFor after a step has
// returned. Guarded by the session's lock.
type lateWatch struct {
	until time.Time
	key   string
	// untold: a check was found with no call running, so the AI has not been
	// told yet that the task needs the user.
	untold bool
}

// scanAfterAction looks for a check that only the user can complete, and ends
// once the page has taken in the step. It never changes refs, collects page
// text, or marks an empty or failed scan as completed by the user.
//
// It waits for all of lookFor when leaving early could miss one: after a
// submit on a page that carries a CAPTCHA, even a hidden one, and while
// nothing has come of the step yet.
func (s *session) scanAfterAction(call context.Context, step afterStep) {
	until := time.Now().Add(lookFor)
	s.late = lateWatch{untold: s.late.untold}
	ctx, cancel := context.WithDeadline(call, until)
	defer cancel()
	// held: the last scan gave a reason to stay.
	held := step.framed
	// looked: when the last scan that saw the whole page in time began.
	var looked time.Time
	for next := time.Now(); ctx.Err() == nil; {
		done := !held && s.quiet(ctx, step.mark) && s.hasResult(step.mark)
		if done || !time.Now().Before(next) {
			next = time.Now().Add(lookEvery)
			s.serviceView(ctx)
			began := time.Now()
			scan, complete := s.scanBlockers(ctx)
			if complete && ctx.Err() == nil {
				looked = began
			}
			if len(scan.Blockers) > 0 {
				s.updateAttention(ctx, scan.Blockers)
				return
			}
			carriesCaptcha := step.sends && len(scan.Captcha) > 0
			held = step.framed || carriesCaptcha || !complete || scan.Ready != "complete"
			if done && !held {
				s.keepLooking(until, step.key)
				return
			}
		}
		if !waitTick(ctx, 100*time.Millisecond) {
			break
		}
	}
	s.lookAtTheEnd(call, until, looked, step.key)
}

// lookAtTheEnd looks once more when the time for a step is over and no scan
// saw the whole page in its last moments: a browser that stood still for a
// while held the scans up until it was too late for them. A check it showed in
// that time is still found.
//
// It first waits until the page answers again, however long the browser stands
// still. That costs a step no time: its result says where the page is, so it
// waits for the same answer anyway. Only then does the look's own second
// begin. When a part of the page still gives no answer, keepLooking goes on
// for another lookFor: what it finds reaches the person at once and the AI
// with its next call.
func (s *session) lookAtTheEnd(call context.Context, until, looked time.Time, key string) {
	if call.Err() != nil || !looked.Before(until.Add(-lookEvery)) || !s.live() {
		return
	}
	s.domState(call, "")
	lookCtx, stop := context.WithTimeout(call, time.Second)
	scan, complete := s.scanBlockers(lookCtx)
	stop()
	if len(scan.Blockers) > 0 {
		ctx, cancel := context.WithTimeout(call, lookFor)
		defer cancel()
		s.updateAttention(ctx, scan.Blockers)
		return
	}
	if !complete {
		s.keepLooking(time.Now().Add(lookFor), key)
	}
}

// keepLooking goes on looking, with no call waiting for it, until the time a
// step used to take is over. A browser that stands still answers no look, so
// it then goes on until one is answered, for as long as a call would wait.
// What it finds reaches the person at once and the AI with its next call.
func (s *session) keepLooking(until time.Time, key string) {
	s.late.until, s.late.key = until, key
	last := until.Add(CallBudget)
	go func() {
		for {
			select {
			case <-s.m.stop:
				return
			case <-time.After(lookEvery / 2):
			}
			if s.mu.TryLock() {
				over := !s.late.until.Equal(until)
				if !over {
					found, answered := s.lookLate(context.Background())
					now := time.Now()
					over = found || now.After(until) && (answered || now.After(last))
				}
				s.mu.Unlock()
				if over {
					return
				}
			} else if time.Now().After(until) {
				return // The call that holds the session looks before it returns.
			}
		}
	}()
}

// lookLate looks once more after a step that returned early. It reports
// whether it found a check that only the user can complete, and whether the
// page answered at all; with nothing left to look for, there is no question.
func (s *session) lookLate(ctx context.Context) (found, answered bool) {
	if s.late.until.IsZero() || !s.live() || s.cp.State != StateActive {
		return false, true
	}
	ctx, cancel := context.WithTimeout(ctx, lookFor)
	defer cancel()
	lookCtx, stop := context.WithTimeout(ctx, time.Second)
	defer stop()
	scan, _ := s.scanBlockers(lookCtx)
	if len(scan.Blockers) == 0 {
		return false, scan.Ready != ""
	}
	s.updateAttention(ctx, scan.Blockers)
	s.late.untold = true
	s.unsettle(s.late.key)
	_ = s.flush()
	return true, true
}

// unsettle takes back what was recorded of a submit's result: a check came up,
// so the site may not have accepted it yet.
func (s *session) unsettle(key string) {
	eff := s.cp.effect(key)
	if eff == nil || eff.Status == EffectNotDispatched {
		return
	}
	eff.Status, eff.NothingSent, eff.SettledBy, eff.Evidence = EffectUnverified, false, "", ""
	delete(s.unsent, key)
}

// replayed answers a submit key that was already sent from the checkpoint:
// retries after a navigation must never reach the page again.
func (s *session) replayed(args map[string]any) map[string]any {
	if protocol.OptionalString(args, "effect") != "submit" {
		return nil
	}
	prev := s.cp.effect(protocol.OptionalString(args, "idempotency_key"))
	if prev == nil || prev.Status == EffectNotDispatched || s.stillUnsent(prev) {
		return nil
	}
	return map[string]any{"replayed": true, "effect": *prev, "note": "This submit was already sent; it was not repeated."}
}

// stopBeforeStep looks at the page before a step touches it. A CAPTCHA, code
// or password request the task has not been told about stops the step: nothing
// is done or recorded as sent, and the user is asked. Once the task has been
// told, steps go on as before.
func (s *session) stopBeforeStep(ctx context.Context) map[string]any {
	if s.cp.State == StateNeedsUser && !s.late.untold {
		return nil
	}
	lookCtx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	scan, _ := s.scanBlockers(lookCtx)
	tracePhase(ctx, "look")
	if len(scan.Blockers) == 0 {
		return nil
	}
	s.updateAttention(ctx, scan.Blockers)
	if time.Now().Before(s.late.until) {
		s.unsettle(s.late.key)
	}
	out := s.pageState(ctx)
	out["navigated"] = false
	out["note"] = "This step was not done: before it began, the page asked for something only the user can complete. This call clicked, entered and sent nothing. When the user has finished, take a new browser_runner_snapshot and do the step again."
	return out
}

// stopBeforeLeaving is stopBeforeStep for going to another address. A page
// that merely asks for a password may be left; one that may still hold up a
// submit may not.
func (s *session) stopBeforeLeaving(ctx context.Context) map[string]any {
	if !s.late.untold && s.cp.unresolved() == nil {
		return nil
	}
	return s.stopBeforeStep(ctx)
}

// wait holds until a text, an address or the end of loading. It ends early when
// the last step turns out to need the user.
func (m *Manager) wait(ctx context.Context, s *session, args map[string]any) (map[string]any, error) {
	ms, e := protocol.Integer(args, "timeout_ms", 10000, 250, 30000)
	if e != nil {
		return nil, e
	}
	text := protocol.OptionalString(args, "text")
	urlPart := protocol.OptionalString(args, "url_contains")
	if len(text) > 200 || len(urlPart) > 300 {
		return nil, errors.New("text and url_contains are limited to 200 and 300 characters.")
	}
	deadline := m.now().Add(time.Duration(ms) * time.Millisecond)
	cameUp := func() bool {
		if !time.Now().Before(s.late.until) {
			return false
		}
		found, _ := s.lookLate(ctx)
		return found
	}
	for {
		found, page := s.probeAll(ctx, text)
		href := s.currentHref()
		ok := (text == "" || found) && (urlPart == "" || strings.Contains(href, urlPart))
		if text == "" && urlPart == "" {
			ok = page != nil && page["ready"] == "complete"
		}
		if ok || !m.now().Before(deadline) || ctx.Err() != nil || cameUp() {
			out := s.pageState(ctx)
			out["matched"] = ok
			if d := s.takeDialogs(); len(d) > 0 {
				out["dialogs"] = d
			}
			return out, nil
		}
		time.Sleep(250 * time.Millisecond)
	}
}
