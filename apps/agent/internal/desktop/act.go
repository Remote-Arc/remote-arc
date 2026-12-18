package desktop

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

var pointerActions = map[string]bool{"click": true, "double_click": true, "right_click": true, "move": true, "drag": true, "scroll": true}

// keyNames are the keys desktop_act accepts. Text goes through action=type.
var keyNames = func() map[string]bool {
	names := map[string]bool{}
	for _, k := range strings.Fields("ctrl alt shift win enter tab escape backspace delete insert home end pageup pagedown up down left right space menu f1 f2 f3 f4 f5 f6 f7 f8 f9 f10 f11 f12") {
		names[k] = true
	}
	for c := 'a'; c <= 'z'; c++ {
		names[string(c)] = true
	}
	for c := '0'; c <= '9'; c++ {
		names[string(c)] = true
	}
	return names
}()

var keyAliases = map[string]string{"control": "ctrl", "cmd": "win", "meta": "win", "super": "win", "windows": "win", "return": "enter", "esc": "escape", "del": "delete", "pgup": "pageup", "pgdn": "pagedown", "arrowup": "up", "arrowdown": "down", "arrowleft": "left", "arrowright": "right", "option": "alt"}

var modifiers = map[string]bool{"ctrl": true, "alt": true, "shift": true, "win": true}

// parseKeys turns "ctrl+shift+s" into its keys, modifiers first as written.
func parseKeys(value string) ([]string, error) {
	parts := strings.Split(strings.ToLower(strings.ReplaceAll(value, " ", "")), "+")
	if value == "" || len(parts) > 5 {
		return nil, fail(ErrInvalidRequest, "keys must be one key or a combination such as ctrl+s, with at most 5 keys")
	}
	keys := []string{}
	for i, part := range parts {
		if alias, ok := keyAliases[part]; ok {
			part = alias
		}
		if !keyNames[part] {
			return nil, fail(ErrInvalidRequest, "unknown key "+strconv.Quote(part)+". Use action=type for text.")
		}
		if i < len(parts)-1 && !modifiers[part] {
			return nil, fail(ErrInvalidRequest, "only ctrl, alt, shift and win can be held in a combination; "+part+" must come last")
		}
		keys = append(keys, part)
	}
	return keys, nil
}

func keySteps(keys []string) []Step {
	steps := []Step{}
	for _, k := range keys {
		steps = append(steps, Step{Kind: StepKeyDown, Key: k})
	}
	for i := len(keys) - 1; i >= 0; i-- {
		steps = append(steps, Step{Kind: StepKeyUp, Key: keys[i]})
	}
	return steps
}

func textSteps(text string) []Step {
	steps := []Step{}
	for _, r := range strings.ReplaceAll(text, "\r\n", "\n") {
		switch r {
		case '\r':
			continue
		case '\n':
			steps = append(steps, typedKey("enter")...)
		case '\t':
			steps = append(steps, typedKey("tab")...)
		default:
			for _, unit := range utf16.Encode([]rune{r}) {
				steps = append(steps, Step{Kind: StepChar, Char: unit})
			}
		}
		// A short pause keeps slow editors and IMEs from dropping characters.
		steps = append(steps, Step{Kind: StepPause, Pause: 4 * time.Millisecond})
	}
	return steps
}

// typedKey is Enter or Tab standing for a line break or tab in typed text.
func typedKey(key string) []Step {
	steps := keySteps([]string{key})
	for i := range steps {
		steps[i].Typed = true
	}
	return steps
}

func clickSteps(x, y int, button string, count int) []Step {
	steps := []Step{{Kind: StepMove, X: x, Y: y}, {Kind: StepPause, Pause: 30 * time.Millisecond}}
	for i := 0; i < count; i++ {
		if i > 0 {
			steps = append(steps, Step{Kind: StepPause, Pause: 60 * time.Millisecond})
		}
		steps = append(steps, Step{Kind: StepButtonDown, Button: button}, Step{Kind: StepButtonUp, Button: button})
	}
	return steps
}

func dragSteps(fromX, fromY, toX, toY int) []Step {
	steps := []Step{{Kind: StepMove, X: fromX, Y: fromY}, {Kind: StepPause, Pause: 40 * time.Millisecond}, {Kind: StepButtonDown, Button: "left"}}
	const parts = 12
	for i := 1; i <= parts; i++ {
		steps = append(steps,
			Step{Kind: StepPause, Pause: 15 * time.Millisecond},
			Step{Kind: StepMove, X: fromX + (toX-fromX)*i/parts, Y: fromY + (toY-fromY)*i/parts})
	}
	return append(steps, Step{Kind: StepPause, Pause: 40 * time.Millisecond}, Step{Kind: StepButtonUp, Button: "left"})
}

// target resolves ref=e# or x,y from a snapshot to a physical point.
func (s *snapshot) target(args map[string]any, xKey, yKey string) (int, int, error) {
	if ref := protocol.OptionalString(args, "ref"); ref != "" && xKey == "x" {
		n, err := strconv.Atoi(strings.TrimPrefix(ref, "e"))
		if !strings.HasPrefix(ref, "e") || err != nil || n < 1 || n > len(s.elements) {
			return 0, 0, fail(ErrInvalidRequest, "ref "+strconv.Quote(ref)+" is not an element of snapshot "+s.id)
		}
		b := s.elements[n-1].Bounds.intersect(s.display)
		return b.X + b.W/2, b.Y + b.H/2, nil
	}
	x, xok := args[xKey].(float64)
	y, yok := args[yKey].(float64)
	if !xok || !yok {
		return 0, 0, fail(ErrInvalidRequest, "give ref=e# from the snapshot, or "+xKey+" and "+yKey+" in screenshot pixels")
	}
	return s.toPhysical(int(x), int(y))
}

func (m *Manager) actLocked(ctx context.Context, args map[string]any) (any, error) {
	if _, ok := args["actions"]; ok {
		return m.batchLocked(ctx, args)
	}
	action := protocol.OptionalString(args, "action")
	id := protocol.OptionalString(args, "snapshot_id")
	var snap *snapshot
	if id != "" {
		var err error
		if snap, err = m.findLocked(id); err != nil {
			return nil, err
		}
	}
	var result map[string]any
	var err error
	switch {
	case action == "open":
		result, _, err = m.openLocked(ctx, args, true)
	case action == "quit":
		result, err = m.quitLocked(ctx, snap, args)
	case action == "wait_for":
		result, _, err = m.waitForLocked(ctx, args)
	case snap == nil:
		return nil, fail(ErrInvalidRequest, "snapshot_id is required: take desktop_snapshot first and act on what it shows")
	default:
		result, err = m.stepLocked(ctx, snap, args, snap.foreground)
	}
	if err != nil {
		return nil, err
	}
	return m.afterLocked(action, args, result)
}

// stepLocked runs one action on snapshot snap; keys go only to keysTo. snap
// is nil in a batch whose earlier action brought up the window keys go to.
func (m *Manager) stepLocked(ctx context.Context, snap *snapshot, args map[string]any, keysTo Window) (map[string]any, error) {
	action := protocol.OptionalString(args, "action")
	var err error
	var steps []Step
	var pointX, pointY int
	pointer := pointerActions[action]
	if snap == nil && (pointer || action == "focus_window") {
		return nil, fail(ErrInvalidRequest, "snapshot_id is required for "+action+": take desktop_snapshot first")
	}
	if pointer {
		if pointX, pointY, err = snap.target(args, "x", "y"); err != nil {
			return nil, err
		}
	}
	switch action {
	case "click":
		button := protocol.OptionalString(args, "button")
		if button == "" {
			button = "left"
		}
		if button != "left" && button != "right" && button != "middle" {
			return nil, fail(ErrInvalidRequest, "button must be left, right or middle")
		}
		steps = clickSteps(pointX, pointY, button, 1)
	case "double_click":
		steps = clickSteps(pointX, pointY, "left", 2)
	case "right_click":
		steps = clickSteps(pointX, pointY, "right", 1)
	case "move":
		steps = []Step{{Kind: StepMove, X: pointX, Y: pointY}}
	case "drag":
		toX, toY, err := snap.target(args, "to_x", "to_y")
		if err != nil {
			return nil, err
		}
		if err := m.allowedAt(toX, toY); err != nil {
			return nil, err
		}
		steps = dragSteps(pointX, pointY, toX, toY)
	case "scroll":
		amount, err := protocol.Integer(args, "amount", 3, 1, 20)
		if err != nil {
			return nil, fail(ErrInvalidRequest, err.Error())
		}
		wheel := map[string]Step{
			"up":    {Kind: StepWheel, DY: amount},
			"down":  {Kind: StepWheel, DY: -amount},
			"left":  {Kind: StepWheel, DX: -amount},
			"right": {Kind: StepWheel, DX: amount},
		}
		step, ok := wheel[protocol.OptionalString(args, "direction")]
		if !ok {
			return nil, fail(ErrInvalidRequest, "direction must be up, down, left or right")
		}
		steps = []Step{{Kind: StepMove, X: pointX, Y: pointY}, {Kind: StepPause, Pause: 30 * time.Millisecond}, step}
	case "type":
		text := protocol.OptionalString(args, "text")
		if text == "" || len([]rune(text)) > maxTextRunes {
			return nil, fail(ErrInvalidRequest, fmt.Sprintf("text must be 1 to %d characters", maxTextRunes))
		}
		steps = textSteps(text)
	case "key":
		keys, err := parseKeys(protocol.OptionalString(args, "keys"))
		if err != nil {
			return nil, err
		}
		steps = keySteps(keys)
	case "focus_window":
		return m.focusLocked(snap, args)
	case "wait":
		ms, err := protocol.Integer(args, "ms", 1000, 100, 10000)
		if err != nil {
			return nil, fail(ErrInvalidRequest, err.Error())
		}
		if err := m.waitLocked(ctx, time.Duration(ms)*time.Millisecond); err != nil {
			return nil, err
		}
		return map[string]any{"action": action, "done": true}, nil
	default:
		return nil, fail(ErrInvalidRequest, "action must be click, double_click, right_click, move, drag, scroll, type, key, focus_window or wait")
	}
	if pointer {
		if err := m.allowedAt(pointX, pointY); err != nil {
			return nil, err
		}
		if err := m.sameWindowLocked(snap, pointX, pointY); err != nil {
			return nil, err
		}
	} else if err := m.keyboardTargetLocked(keysTo, snap); err != nil {
		return nil, err
	}
	if pointer {
		endX, endY := pointX, pointY
		if last := lastMove(steps); last != nil {
			endX, endY = last.X, last.Y
		}
		m.noteAIPointer(action, endX, endY)
	} else {
		m.noteAIKeys(action)
	}
	// A click borrows the system pointer: when the person has been using the
	// computer, here or from Live Desktop, it goes back to where they had it.
	backX, backY, cursorErr := m.p.Cursor()
	putBack := pointer && action != "move" && cursorErr == nil && m.personRecent()
	sent, err := m.p.Send(steps, func() bool {
		return ctx.Err() != nil || m.ctl.pausing.Load()
	})
	complete := err == nil && sent == len(steps)
	if !complete {
		m.releaseHeld(steps[:sent])
	}
	// The platforms stop an action when the pointer leaves where it put it: the
	// person took the pointer, so it is theirs now.
	moved := !complete && err == nil && ctx.Err() == nil && !m.ctl.pausing.Load()
	if putBack && sent > 0 && !moved {
		_, _ = m.p.Send([]Step{{Kind: StepMove, X: backX, Y: backY}}, func() bool { return false })
	}
	m.noteAIDone(pointer, complete)
	switch {
	case err != nil:
		return nil, fmt.Errorf("could not send input after %d of %d steps: %v", sent, len(steps), err)
	case complete:
		return map[string]any{"action": action, "done": true, "steps": sent}, nil
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case moved:
		return nil, fail(ErrScreenChanged, fmt.Sprintf("the person moved the pointer while you were acting, so the action stopped after %d of %d steps. Take a new desktop_snapshot before you continue.", sent, len(steps)))
	}
	return nil, fail(ErrAIPaused, fmt.Sprintf("the owner paused Remote Arc in Live Desktop, so the action stopped after %d of %d steps. Wait until they resume it, then take a new desktop_snapshot.", sent, len(steps)))
}

// personRecent reports whether the person used the computer in the last
// pointerReturn, at the computer or from Live Desktop.
func (m *Manager) personRecent() bool {
	if last := m.p.LastUserInput(); !last.IsZero() && m.now().Sub(last) < pointerReturn {
		return true
	}
	m.ctl.mu.Lock()
	defer m.ctl.mu.Unlock()
	return !m.ctl.lastRemote.IsZero() && m.now().Sub(m.ctl.lastRemote) < pointerReturn
}

// releaseHeld lets go of the buttons and keys a stopped action left down, so
// a drag cut short never leaves a button held.
func (m *Manager) releaseHeld(sent []Step) {
	buttons, keys := map[string]bool{}, map[string]bool{}
	for _, s := range sent {
		switch s.Kind {
		case StepButtonDown:
			buttons[s.Button] = true
		case StepButtonUp:
			delete(buttons, s.Button)
		case StepKeyDown:
			keys[s.Key] = true
		case StepKeyUp:
			delete(keys, s.Key)
		}
	}
	up := []Step{}
	for b := range buttons {
		up = append(up, Step{Kind: StepButtonUp, Button: b})
	}
	for k := range keys {
		up = append(up, Step{Kind: StepKeyUp, Key: k})
	}
	if len(up) > 0 {
		_, _ = m.p.Send(up, func() bool { return false })
	}
}

// waitLocked pauses for d, ending early when the call is cancelled or the
// owner pauses the AI, so a pause never waits for an AI's wait action.
func (m *Manager) waitLocked(ctx context.Context, d time.Duration) error {
	deadline := time.NewTimer(d)
	defer deadline.Stop()
	poll := time.NewTicker(50 * time.Millisecond)
	defer poll.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			return nil
		case <-poll.C:
			if m.ctl.pausing.Load() {
				return fail(ErrAIPaused, "the owner paused Remote Arc in Live Desktop. Wait until they resume it, then take a new desktop_snapshot.")
			}
		}
	}
}

// lastMove is the final pointer move of an input, where the pointer ends.
func lastMove(steps []Step) *Step {
	for i := len(steps) - 1; i >= 0; i-- {
		if steps[i].Kind == StepMove {
			return &steps[i]
		}
	}
	return nil
}

// sameWindowLocked refuses a click whose target is now in a different window
// than the snapshot showed there: the person (or an app) changed the screen,
// so the AI must look again rather than click something it has not seen.
func (m *Manager) sameWindowLocked(snap *snapshot, x, y int) error {
	now, err := m.p.WindowAt(x, y)
	if err != nil {
		return fmt.Errorf("could not identify the window at that point: %v", err)
	}
	var then uintptr
	for _, w := range snap.windows {
		if !w.Minimized && w.Bounds.contains(x, y) {
			then = w.Handle
			break
		}
	}
	// A snapshot lists at most maxWindows windows; past that, an empty spot
	// may just be a window it left out.
	if (then != 0 || len(snap.windows) < maxWindows) && now.Handle != then {
		return fail(ErrScreenChanged, "a different window is at that point than in snapshot "+snap.id+": the screen changed. Take a new desktop_snapshot and act on what it shows.")
	}
	return nil
}

// allowedAt refuses pointer input to a blocked app's window.
func (m *Manager) allowedAt(x, y int) error { return allowedAtOn(m.p, x, y) }

// allowedAtOn refuses input at a protected window of p.
func allowedAtOn(p platform, x, y int) error {
	w, err := p.WindowAt(x, y)
	if err != nil {
		return fmt.Errorf("could not identify the window at that point: %v", err)
	}
	if blockedApps[w.App] {
		return fail(ErrAppBlocked, w.App+" is protected: Remote Arc never sends input to password managers or system security prompts. Ask the user to do this step.")
	}
	return nil
}

// keyboardTargetLocked refuses typing when focus moved from keysTo (the
// snapshot's window in front, or the one the batch's own last action brought
// up) or is on a blocked app, so keys never land somewhere the AI has not seen.
func (m *Manager) keyboardTargetLocked(keysTo Window, snap *snapshot) error {
	windows, err := m.p.Windows()
	if err != nil {
		return fmt.Errorf("could not identify the foreground window: %v", err)
	}
	for _, w := range windows {
		if !w.Foreground {
			continue
		}
		if blockedApps[w.App] {
			return fail(ErrAppBlocked, w.App+" is protected: Remote Arc never types into password managers or system security prompts. Ask the user to do this step.")
		}
		if w.Handle != keysTo.Handle {
			seen := "the batch's last action left"
			if snap != nil && keysTo.Handle == snap.foreground.Handle {
				seen = "snapshot " + snap.id + " showed"
			}
			return fail(ErrFocusChanged, "a different window is in front than "+seen+". Take a new desktop_snapshot, then focus the intended window.")
		}
		return nil
	}
	return fail(ErrFocusChanged, "no window has keyboard focus. Click the intended window first.")
}

func (m *Manager) focusLocked(snap *snapshot, args map[string]any) (map[string]any, error) {
	ref := protocol.OptionalString(args, "ref")
	n, err := strconv.Atoi(strings.TrimPrefix(ref, "w"))
	if !strings.HasPrefix(ref, "w") || err != nil || n < 1 || n > len(snap.windows) {
		return nil, fail(ErrInvalidRequest, "focus_window needs ref=w# from the windows of snapshot "+snap.id)
	}
	w := snap.windows[n-1]
	if blockedApps[w.App] {
		return nil, fail(ErrAppBlocked, w.App+" is protected. Ask the user to do this step.")
	}
	if err := m.p.Focus(w); err != nil {
		return nil, fmt.Errorf("could not bring the window to the front: %v", err)
	}
	return map[string]any{"action": "focus_window", "done": true}, nil
}

// afterLocked is an action's result, with a new snapshot when args asks.
func (m *Manager) afterLocked(action string, args map[string]any, result map[string]any) (any, error) {
	if result == nil {
		result = map[string]any{"action": action, "done": true}
	}
	if protocol.Bool(args, "snapshot") {
		// Give the application a moment to draw the result of the input.
		time.Sleep(350 * time.Millisecond)
		snap, err := m.snapshotLocked(map[string]any{})
		if err != nil {
			result["snapshot_error"] = err.Error() + " Call desktop_snapshot."
		} else {
			result["snapshot"] = snap
		}
	} else {
		result["next_action"] = "Take desktop_snapshot to see the result before the next step."
	}
	return result, nil
}
