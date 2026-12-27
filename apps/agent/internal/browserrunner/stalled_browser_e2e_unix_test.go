//go:build !windows

package browserrunner

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A browser that stands still for a while after its page has shown a check
// holds the step's scans up until the time for them is over, as one of
// GitHub's Macs did. The check was on the page well before the step ended, so
// it still stops the submit and goes to the user.
//
// The page tells the test server when it shows its check, and the browser and
// every process it started are stopped with SIGSTOP at once. After 2.5 s the
// scans have a moment left. After 5 s none has: the step waits for the page to
// answer, as it does for its result, and looks then.
func TestE2ECheckShownBeforeTheBrowserStoodStillStopsTheSubmit(t *testing.T) {
	for _, stall := range []time.Duration{2500 * time.Millisecond, 5 * time.Second} {
		for _, c := range checks {
			t.Run(fmt.Sprintf("%s for %v", c.check, stall), func(t *testing.T) {
				setUpWithin(t, 3, func() string { return standStillInAStep(t, stall, c.check, c.kind) })
			})
		}
	}
}

// Once a submit was answered, the step returns and the look-out goes on. A
// browser that stands still until its time is over holds it up as well, so it
// lasts until the page has answered a look: the person is told without a call,
// and the AI with its next one.
func TestE2ELookOutOutlastsABrowserThatStandsStill(t *testing.T) {
	for _, c := range checks {
		t.Run(c.check, func(t *testing.T) {
			setUpWithin(t, 3, func() string { return standStillAfterAStep(t, 5*time.Second, c.check, c.kind) })
		})
	}
}

// checks are the kinds of check a page can show, and what the person is asked for.
var checks = []struct{ check, kind string }{{"puzzle", "captcha"}, {"password", "sign_in"}, {"code", "otp"}}

// checkAfter is how long after the submit the page shows its check.
const checkAfter = 2500

// setUpWithin runs a case that a slow computer may not set up: its page can
// show the check too late, or the Agent can see it in the moment before the
// browser stops. Neither is the case under test, so it is set up again. The
// case says why it was not set up, or "" when it was and passed.
func setUpWithin(t *testing.T, tries int, run func() string) {
	t.Helper()
	for try := 1; ; try++ {
		why := run()
		if why == "" {
			return
		}
		t.Logf("try %d did not set the case up: %s", try, why)
		if try == tries {
			t.Fatalf("%d tries did not set the case up; the last: %s", tries, why)
		}
	}
}

// standStillInAStep submits a form whose page shows a check, and stops the
// browser as soon as it has. A missed check fails the test.
func standStillInAStep(t *testing.T, stall time.Duration, check, kind string) string {
	p := newPagesTask(t)
	p.act(map[string]any{"action": "navigate", "url": p.base + fmt.Sprintf("/polled?check=%s&after=%d&tell=1", check, checkAfter)})
	type stop struct {
		after   int64
		at      time.Time
		stopped bool
	}
	done, stopped := make(chan struct{}), make(chan stop, 1)
	go func() {
		select {
		case after := <-p.shown:
			// Shown this late, a scan should still have half a second to
			// see the check before the step's time for scans is over.
			if after > (lookFor - lookEvery).Milliseconds() {
				stopped <- stop{after: after}
				return
			}
			at := time.Now()
			if still := standStill(t, p.s.proc.cmd.Process.Pid, stall); still < stall {
				t.Errorf("the browser stood still for only %v", still)
			}
			stopped <- stop{after, at, true}
		case <-done:
			stopped <- stop{}
		}
	}()
	out, took := p.clickHere("button", "send form", "submit")
	close(done)
	st := <-stopped
	t.Logf("%d ms, state %v; the page showed its check %d ms after the submit", took.Milliseconds(), out["session_state"], st.after)
	switch {
	case st.after == 0:
		return "the page showed its check only after the step had ended"
	case !st.stopped:
		return fmt.Sprintf("the page showed its check %d ms after the submit, too late to be sure of a look", st.after)
	case p.seenBefore(st.at):
		return "the Agent saw the check before the browser stood still"
	}
	if out["session_state"] != StateNeedsUser || out["next_action"] != "browser_runner_wait until=user_done" || effectStatus(out) != EffectUnverified {
		t.Fatalf("the check was missed: %v", out)
	}
	if events := p.m.PendingAttention(); len(events) != 1 || events[0].Kind != kind {
		t.Fatalf("notice %+v", events)
	}
	return ""
}

// standStillAfterAStep submits a form that is answered at once, and stops the
// browser as soon as the page shows its check, after the step has returned.
func standStillAfterAStep(t *testing.T, stall time.Duration, check, kind string) string {
	p := newPagesTask(t)
	out, _ := p.click(fmt.Sprintf("/answered?check=%s&after=%d&tell=1", check, checkAfter), "button", "send form", "submit")
	if out["session_state"] != StateActive || !p.leftEarly() {
		return fmt.Sprintf("the step did not return before the check: %v", out["session_state"])
	}
	select {
	case <-p.shown:
	case <-time.After(time.Minute):
		t.Fatal("the page did not show its check for a minute")
	}
	at := time.Now()
	standStill(t, p.s.proc.cmd.Process.Pid, stall)
	if p.seenBefore(at) {
		return "the Agent saw the check before the browser stood still"
	}
	if left := time.Until(p.lookOutEnds()); left > 0 {
		return fmt.Sprintf("the look-out had %v left when the browser went on", left)
	}
	for deadline := time.Now().Add(lookFor); len(p.m.PendingAttention()) == 0 && time.Now().Before(deadline); {
		time.Sleep(50 * time.Millisecond)
	}
	if events := p.m.PendingAttention(); len(events) != 1 || events[0].Kind != kind {
		t.Fatalf("the person was not told without a call: %+v", events)
	}
	next := p.snapshot()
	if next["session_state"] != StateNeedsUser || next["next_action"] != "browser_runner_wait until=user_done" {
		t.Fatalf("the next call does not say the task waits for the user: %v", next)
	}
	if eff := p.s.cp.effect(p.key()); eff == nil || eff.Status != EffectUnverified {
		t.Fatalf("effect %+v", eff)
	}
	return ""
}

// lookOutEnds is the time until which the last step's look-out was to go on.
func (p *pagesTask) lookOutEnds() time.Time {
	p.s.mu.Lock()
	defer p.s.mu.Unlock()
	return p.s.late.until
}

// seenBefore reports whether the Agent had noted the check before a moment.
func (p *pagesTask) seenBefore(at time.Time) bool {
	p.s.mu.Lock()
	since := p.s.cp.AttentionSince
	p.s.mu.Unlock()
	seen, e := time.Parse(time.RFC3339Nano, since)
	return e == nil && seen.Before(at.Truncate(time.Millisecond))
}

// standStill stops a process and all it started for a while, and says how long
// they were stopped. They go on again even when the test has failed.
func standStill(t *testing.T, root int, d time.Duration) time.Duration {
	pids := []int{root}
	for i := 0; i < len(pids); i++ {
		out, _ := exec.Command("pgrep", "-P", strconv.Itoa(pids[i])).Output()
		for _, f := range strings.Fields(string(out)) {
			if pid, e := strconv.Atoi(f); e == nil {
				pids = append(pids, pid)
			}
		}
	}
	goOn := func() {
		for _, pid := range pids {
			_ = syscall.Kill(pid, syscall.SIGCONT)
		}
	}
	defer goOn()
	for _, pid := range pids {
		_ = syscall.Kill(pid, syscall.SIGSTOP)
	}
	start := time.Now()
	time.Sleep(d)
	goOn()
	t.Logf("stood %d processes still for %v", len(pids), d)
	return time.Since(start)
}
