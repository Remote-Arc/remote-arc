package desktop

import (
	"context"
	"strings"
	"testing"
	"time"
)

func keyDowns(steps []Step, key string) int {
	n := 0
	for _, s := range steps {
		if s.Kind == StepKeyDown && s.Key == key {
			n++
		}
	}
	return n
}

func stoppedWith(t *testing.T, out map[string]any, completed int, prefix string) {
	t.Helper()
	stopped, _ := out["stopped"].(map[string]any)
	why, _ := stopped["error"].(string)
	if out["done"] != false || out["completed"] != completed || !strings.HasPrefix(why, prefix) {
		t.Fatalf("want a stop after %d with %q, got %v", completed, prefix, out)
	}
}

func TestBatchKeysNeverFollowAnotherAppsWindow(t *testing.T) {
	m, l := launchFixture(t)
	snap(t, m, map[string]any{})
	popup := Window{Handle: 90, Title: "Update ready", App: "updater.exe", PID: 90, Bounds: Rect{100, 100, 300, 200}}
	l.onSend = func(i int) {
		if i == 2 && l.windows[0].Handle != popup.Handle {
			l.bringUp(popup) // comes up on its own while the AI types
		}
	}
	out, err := act(m, map[string]any{"snapshot_id": "d1", "actions": []any{
		map[string]any{"action": "type", "text": "report"},
		map[string]any{"action": "key", "keys": "enter"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	stoppedWith(t, out, 1, ErrFocusChanged)
	if typed(l.sent) != "report" || keyDowns(l.sent, "enter") != 0 {
		t.Fatalf("Enter went to the pop-up: %q %d", typed(l.sent), keyDowns(l.sent, "enter"))
	}

	// A dialog of the app the keys went to gets the next ones.
	m, l = launchFixture(t)
	snap(t, m, map[string]any{})
	dialog := Window{Handle: 91, Title: "Save As", App: "notepad.exe", Bounds: Rect{100, 100, 400, 300}}
	l.onSend = func(i int) {
		if i == 3 && l.windows[0].Handle != dialog.Handle {
			l.bringUp(dialog) // ctrl+s opened it
		}
	}
	out, err = act(m, map[string]any{"snapshot_id": "d1", "actions": []any{
		map[string]any{"action": "key", "keys": "ctrl+s"},
		map[string]any{"action": "type", "text": "notes"},
		map[string]any{"action": "key", "keys": "enter"},
	}})
	if err != nil || out["done"] != true || typed(l.sent) != "notes" || keyDowns(l.sent, "enter") != 1 {
		t.Fatalf("keys follow the app's own dialog: %v %v %q", out, err, typed(l.sent))
	}

	// Without a snapshot, whatever comes up after a quit never gets keys.
	m, l = launchFixture(t)
	out, err = act(m, map[string]any{"actions": []any{
		map[string]any{"action": "quit", "target": "Notepad"},
		map[string]any{"action": "type", "text": "x"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	stoppedWith(t, out, 1, ErrInvalidRequest)
	if len(l.sent) != 0 {
		t.Fatalf("typed into a window nobody saw: %q", typed(l.sent))
	}
}

func TestBatchStopsWhenTheOwnerActsFromLiveDesktopButNotForAHover(t *testing.T) {
	for _, c := range []struct {
		name  string
		event map[string]any
		typed string
	}{
		{"hover", moveTo(0.5, 0.5), "ab"},
		{"click", map[string]any{"kind": "click", "x": 0.5, "y": 0.5, "display": 0.0}, "a"},
		{"key", map[string]any{"kind": "key", "key": "shift", "down": true}, "a"},
	} {
		m, l := launchFixture(t)
		snap(t, m, map[string]any{})
		sent := false
		l.onSend = func(i int) {
			if !sent {
				sent = true
				later := m.now().Add(time.Second)
				m.now = func() time.Time { return later }
				m.remoteInput("viewer", 1, c.event, -1)
			}
		}
		out, err := act(m, map[string]any{"snapshot_id": "d1", "actions": []any{
			map[string]any{"action": "type", "text": "a"},
			map[string]any{"action": "type", "text": "b"},
		}})
		if err != nil || typed(l.sent) != c.typed {
			t.Fatalf("%s: typed %q: %v %v", c.name, typed(l.sent), out, err)
		}
		if c.typed == "a" {
			stoppedWith(t, out, 1, ErrScreenChanged)
		}
	}
}

func TestBatchStopsWhenTheOwnerPausesTheAI(t *testing.T) {
	m, l := launchFixture(t)
	snap(t, m, map[string]any{})
	l.onSend = func(i int) {
		if i == 3 { // the last step of ctrl+s: the owner presses Pause AI
			m.ctl.mu.Lock()
			m.ctl.paused = true
			m.ctl.mu.Unlock()
		}
	}
	out, err := act(m, map[string]any{"snapshot_id": "d1", "actions": []any{
		map[string]any{"action": "key", "keys": "ctrl+s"},
		map[string]any{"action": "quit", "target": "Notepad"},
	}})
	if err != nil {
		t.Fatal(err)
	}
	stoppedWith(t, out, 1, ErrAIPaused)
	if len(l.quit) != 0 || out["snapshot"] != nil {
		t.Fatalf("nothing more after the pause, not even a look: %v %v", l.quit, out)
	}
}

func TestBatchStopsBeforeTheRelayStopsWaiting(t *testing.T) {
	m, l := launchFixture(t)
	snap(t, m, map[string]any{})
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	result, err := m.Call(ctx, "desktop_act", map[string]any{"snapshot_id": "d1", "actions": []any{
		map[string]any{"action": "wait", "ms": 100.0},
		map[string]any{"action": "wait", "ms": 10000.0},
		map[string]any{"action": "key", "keys": "enter"},
	}}, enabled)
	if err != nil {
		t.Fatal(err)
	}
	out := result.(map[string]any)
	if time.Since(start) > 2*time.Second {
		t.Fatalf("it ran past its deadline: %v", time.Since(start))
	}
	stoppedWith(t, out, 1, "the call ran out of time")
	if keyDowns(l.sent, "enter") != 0 || out["snapshot"] != nil {
		t.Fatalf("nothing after the deadline: %v", out)
	}
}
