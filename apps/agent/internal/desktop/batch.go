package desktop

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// desktop_act with actions runs several actions in one call
// (docs/live-computer.md, "Several actions at once"), so an AI that knows the
// next steps does not look at the screen between each: open an app, wait for
// it, type into it. Each action keeps its own checks. Keys go only to the
// window the snapshot showed in front, to the window open, focus_window or
// wait_for brought to the front, or to a window of the same app that came up
// after them (a dialog the keys opened). A window of another app that comes
// up on its own never gets them: the next key is refused. A click lands only
// where the snapshot showed that window, and only while the window in front
// is still the snapshot's. When the person uses the computer, here or from
// Live Desktop, the owner pauses the AI, the screen locks, the call runs out
// of time, or an action is refused after the first, the batch stops there
// and returns what it did, with a new snapshot when there is time for one.

const maxBatch = 20

// batchActions are the actions a batch may hold.
var batchActions = map[string]bool{
	"click": true, "double_click": true, "right_click": true, "move": true, "drag": true,
	"scroll": true, "type": true, "key": true, "focus_window": true, "wait": true,
	"wait_for": true, "open": true, "quit": true,
}

// settle is how long the window in front must stay the same after an action
// before the next one, and settleMax the longest it waits for that.
var settle, settleMax = 150 * time.Millisecond, 800 * time.Millisecond

// frontWindows lists the windows with the one in front marked, in-process
// where the platform can (a Mac's Windows runs a script).
func (m *Manager) frontWindows() ([]Window, error) {
	if fast, ok := m.p.(keyboardWindowLister); ok {
		if windows, err := fast.KeyboardWindows(); err == nil && windows != nil {
			return windows, nil
		}
	}
	return m.p.Windows()
}

func (m *Manager) front() Window {
	windows, _ := m.frontWindows()
	for _, w := range windows {
		if w.Foreground {
			return w
		}
	}
	return Window{}
}

// settled waits until the window in front has stayed the same for settle.
func (m *Manager) settled(ctx context.Context) Window {
	last, since, end := m.front(), time.Now(), time.Now().Add(settleMax)
	for time.Now().Before(end) && ctx.Err() == nil {
		time.Sleep(50 * time.Millisecond)
		now := m.front()
		if now.Handle != last.Handle {
			last, since = now, time.Now()
		} else if time.Since(since) >= settle {
			break
		}
	}
	return last
}

// windowMatches: the window is one of the app names mean (an app's name and
// its translations), as appWindows finds them: its process, a process the
// name holds, or a title that is the name or ends with it. A title that only
// mentions the app, such as a browser tab's, is not the app. title is a part
// of its title. Either may be empty.
func windowMatches(w Window, names []string, title string) bool {
	if len(names) > 0 && len(appWindows([]Window{w}, names)) == 0 {
		return false
	}
	return title == "" || strings.Contains(strings.ToLower(w.Title), strings.ToLower(title))
}

// waitFront waits up to d for a window matching names and title to be in
// front. With neither, it waits for the screen to settle.
func (m *Manager) waitFront(ctx context.Context, names []string, title string, d time.Duration) (Window, bool) {
	if len(names) == 0 && title == "" {
		return m.settled(ctx), true
	}
	end := time.Now().Add(d)
	for {
		w := m.front()
		if w.Handle != 0 && windowMatches(w, names, title) {
			return w, true
		}
		if !time.Now().Before(end) || ctx.Err() != nil || m.ctl.pausing.Load() {
			return w, false
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// waitGone waits up to d until mine finds none of its windows open.
func (m *Manager) waitGone(ctx context.Context, mine func([]Window) []Window, d time.Duration) bool {
	end := time.Now().Add(d)
	for {
		windows, err := m.frontWindows()
		if err == nil && len(mine(windows)) == 0 {
			return true
		}
		if !time.Now().Before(end) || ctx.Err() != nil {
			return false
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// waitForLocked runs action=wait_for: until a window of app (or titled
// title) is in front, or with gone=true until none is open; ms is the
// longest wait. A wait that runs out is not an error: done is false. It
// returns the window it waited for, once that is in front.
func (m *Manager) waitForLocked(ctx context.Context, args map[string]any) (map[string]any, *Window, error) {
	app := strings.TrimSpace(protocol.OptionalString(args, "app"))
	title := strings.TrimSpace(protocol.OptionalString(args, "title"))
	if app == "" && title == "" {
		return nil, nil, fail(ErrInvalidRequest, "wait_for needs app or title")
	}
	ms, err := protocol.Integer(args, "ms", 5000, 100, 10000)
	if err != nil {
		return nil, nil, fail(ErrInvalidRequest, err.Error())
	}
	d := time.Duration(ms) * time.Millisecond
	var names []string
	if app != "" {
		names = []string{app}
	}
	result := map[string]any{"action": "wait_for"}
	if protocol.Bool(args, "gone") {
		// The same windows the wait for one to appear would find.
		gone := m.waitGone(ctx, func(windows []Window) []Window {
			open := []Window{}
			for _, w := range windows {
				if windowMatches(w, names, title) {
					open = append(open, w)
				}
			}
			return open
		}, d)
		result["done"] = gone
		return result, nil, nil
	}
	w, met := m.waitFront(ctx, names, title, d)
	result["done"] = met
	if !met {
		if w.Handle != 0 && !protectedApp(w.App) {
			result["foreground"] = map[string]any{"app": w.App, "title": clip(w.Title, 120)}
		}
		return result, nil, nil
	}
	return result, &w, nil
}

// batchLocked runs args.actions in order.
func (m *Manager) batchLocked(ctx context.Context, args map[string]any) (any, error) {
	raw, _ := args["actions"].([]any)
	if len(raw) == 0 || len(raw) > maxBatch {
		return nil, fail(ErrInvalidRequest, fmt.Sprintf("actions must hold 1 to %d actions", maxBatch))
	}
	actions := make([]map[string]any, len(raw))
	for i, item := range raw {
		action, ok := item.(map[string]any)
		name := protocol.OptionalString(action, "action")
		if !ok || !batchActions[name] {
			return nil, fail(ErrInvalidRequest, fmt.Sprintf("action %d must be one of click, double_click, right_click, move, drag, scroll, type, key, focus_window, wait, wait_for, open or quit", i+1))
		}
		actions[i] = action
	}
	var snap *snapshot
	if id := protocol.OptionalString(args, "snapshot_id"); id != "" {
		var err error
		if snap, err = m.findLocked(id); err != nil {
			return nil, err
		}
	}
	// keysTo is the window keys may go to: the snapshot's, then the one an
	// action brought to the front, or a window of the same app (keysAfter).
	var keysTo *Window
	if snap != nil {
		keysTo = &snap.foreground
	}
	started := m.now()
	done := []map[string]any{}
	stop := func(i int, action map[string]any, why string) (any, error) {
		out := map[string]any{"action": "actions", "done": false, "completed": i, "results": done,
			"stopped": map[string]any{"action": action["action"], "error": why}}
		// No new look when the call ran out of time or the AI may not act.
		if ctx.Err() == nil && m.aiPausedErr() == nil && m.lockReason() == "" {
			if shot, err := m.snapshotLocked(map[string]any{}); err == nil {
				out["snapshot"] = shot
			}
		}
		return out, nil
	}
	for i, action := range actions {
		if i > 0 {
			if err := m.stopBefore(ctx, started); err != nil {
				return stop(i, action, err.Error())
			}
		}
		result, target, err := m.batchStepLocked(ctx, snap, action, keysTo, i == len(actions)-1)
		if err != nil {
			if i == 0 {
				return nil, err
			}
			if ctx.Err() != nil {
				return stop(i, action, outOfTime)
			}
			return stop(i, action, err.Error())
		}
		done = append(done, result)
		if result["done"] == false || result["in_front"] == false {
			// A wait that ran out, or an app not yet in front: what follows
			// assumed it.
			return stop(i+1, action, "it did not happen in time")
		}
		if i < len(actions)-1 {
			keysTo = keysAfter(keysTo, target, m.settled(ctx))
		}
	}
	return m.afterLocked("actions", args, map[string]any{"action": "actions", "done": true, "completed": len(actions), "results": done})
}

// outOfTime is why a batch stopped when its call ran out of time.
const outOfTime = "the call ran out of time, so the actions stopped here. Take desktop_snapshot to see where they got to."

// stopBefore says why a batch must not run its next action: the call ran
// out of time, the owner paused the AI, the screen locked, or the person
// used the computer, here or from Live Desktop.
func (m *Manager) stopBefore(ctx context.Context, started time.Time) error {
	if ctx.Err() != nil {
		return fmt.Errorf("%s", outOfTime)
	}
	if err := m.aiPausedErr(); err != nil {
		return err
	}
	if reason := m.lockReason(); reason != "" {
		return m.aiLockedError(reason)
	}
	if m.personActedSince(started) {
		return fail(ErrScreenChanged, "the person used the computer, so the actions stopped")
	}
	return nil
}

// keysAfter is the window the next action's keys may go to once the screen
// settled with now in front: the window the action brought to the front
// (target), else the one keys went to before, while it or a window of its
// app (a dialog the keys opened) is in front. A window of another app that
// came up on its own is not: keys stay with the old window, so the next key
// is refused rather than sent there.
func keysAfter(before, target *Window, now Window) *Window {
	base := before
	if target != nil {
		base = target
	}
	if base == nil {
		return nil
	}
	if now.Handle != 0 && (now.Handle == base.Handle || sameApp(now, *base)) {
		return &now
	}
	return base
}

// sameApp reports whether two windows belong to one app. Windows' own apps
// all run in applicationframehost, so for them only the window itself is.
func sameApp(a, b Window) bool {
	if appKey(a.App) == "applicationframehost" || appKey(b.App) == "applicationframehost" {
		return false
	}
	return (a.PID != 0 && a.PID == b.PID) || (a.App != "" && appKey(a.App) == appKey(b.App))
}

// batchStepLocked runs one action of a batch, the batch's last when last.
// It returns the window the action brought to the front for keys, if it
// brought one: open's app, wait_for's window, focus_window's.
func (m *Manager) batchStepLocked(ctx context.Context, snap *snapshot, action map[string]any, keysTo *Window, last bool) (map[string]any, *Window, error) {
	switch protocol.OptionalString(action, "action") {
	case "open":
		return m.openLocked(ctx, action, last)
	case "quit":
		result, err := m.quitLocked(ctx, snap, action)
		return result, nil, err
	case "wait_for":
		return m.waitForLocked(ctx, action)
	}
	// Keys need a window the AI saw in front, or one the batch brought up.
	if keysTo == nil {
		return nil, nil, fail(ErrInvalidRequest, "snapshot_id is required for "+protocol.OptionalString(action, "action")+": take desktop_snapshot first")
	}
	if pointerActions[protocol.OptionalString(action, "action")] && snap != nil && keysTo.Handle != snap.foreground.Handle {
		return nil, nil, fail(ErrScreenChanged, "a different window is in front than in snapshot "+snap.id+", so its coordinates may be out of date. Take a new desktop_snapshot to click in it.")
	}
	result, err := m.stepLocked(ctx, snap, action, *keysTo)
	if err != nil || protocol.OptionalString(action, "action") != "focus_window" {
		return result, nil, err
	}
	w, err := snap.window(protocol.OptionalString(action, "ref"))
	if err != nil {
		return result, nil, nil
	}
	return result, &w, nil
}

// personActedSince reports whether the person used the computer after t:
// at the computer, or with a click, key or scroll from Live Desktop. The
// pointer moving over Live Desktop is not using it.
func (m *Manager) personActedSince(t time.Time) bool {
	if last := m.p.LastUserInput(); !last.IsZero() && last.After(t) {
		return true
	}
	m.ctl.mu.Lock()
	defer m.ctl.mu.Unlock()
	return m.ctl.lastRemoteAct.After(t)
}
