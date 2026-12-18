package desktop

import (
	"sync"
	"testing"
	"time"
)

// How long open takes for a voice command such as "打开 YouTube", on a
// desktop whose browser answers as a Mac's does. The times are a model, not
// a measurement of a Mac: open(1) hands the address over in about 120 ms; a
// browser in the background comes to the front about 250 ms later; the new
// tab's title is the page's own once the page loads, about 1.2 s later; a
// browser that was not running shows its first window after about 1.5 s.

// timedBrowser is a desktop whose windows change on that schedule after
// OpenURL or Launch.
type timedBrowser struct {
	*launchPlatform
	tmu   sync.Mutex
	since time.Time
	// after are the windows at each moment after the request; nil before it.
	after func(elapsed time.Duration) []Window
}

const handOver = 120 * time.Millisecond

func (b *timedBrowser) Windows() ([]Window, error) {
	b.tmu.Lock()
	defer b.tmu.Unlock()
	if b.since.IsZero() {
		return b.launchPlatform.Windows()
	}
	return b.after(time.Since(b.since)), nil
}

func (b *timedBrowser) start() error {
	time.Sleep(handOver)
	b.tmu.Lock()
	b.since = time.Now()
	b.tmu.Unlock()
	return nil
}

func (b *timedBrowser) OpenURL(address string) error { return b.start() }
func (b *timedBrowser) Launch(app App) error         { return b.start() }

var (
	finder   = Window{Handle: 7, Title: "Downloads", App: "Finder", PID: 7, Bounds: Rect{0, 0, 900, 600}}
	chromeAt = func(title string, front bool) Window {
		return Window{Handle: 80, Title: title, App: "Google Chrome", PID: 80, Bounds: Rect{0, 0, 900, 600}, Foreground: front}
	}
)

// browserScenarios are the desktops a voice "打开 YouTube" meets.
var browserScenarios = []struct {
	name   string
	before []Window
	after  func(time.Duration) []Window
	target string
}{
	{
		// The command said again: YouTube is already the tab in front, and
		// the new tab has the same title once it loads.
		name:   "YouTube again, browser in front",
		before: []Window{chromeAt("YouTube", true)},
		after: func(time.Duration) []Window {
			return []Window{chromeAt("YouTube", true)}
		},
		target: "youtube.com",
	},
	{
		name:   "another page in front",
		before: []Window{chromeAt("Google", true)},
		after: func(d time.Duration) []Window {
			if d < 1200*time.Millisecond {
				return []Window{chromeAt("Google", true)}
			}
			return []Window{chromeAt("YouTube", true)}
		},
		target: "youtube.com",
	},
	{
		name:   "browser behind Finder",
		before: []Window{{Handle: 7, Title: "Downloads", App: "Finder", PID: 7, Foreground: true}, chromeAt("Google", false)},
		after: func(d time.Duration) []Window {
			f := finder
			switch {
			case d < 250*time.Millisecond:
				f.Foreground = true
				return []Window{f, chromeAt("Google", false)}
			case d < 1200*time.Millisecond:
				return []Window{chromeAt("Google", true), f}
			}
			return []Window{chromeAt("YouTube", true), f}
		},
		target: "youtube.com",
	},
	{
		name:   "browser not running",
		before: []Window{{Handle: 7, Title: "Downloads", App: "Finder", PID: 7, Foreground: true}},
		after: func(d time.Duration) []Window {
			f := finder
			if d < 1500*time.Millisecond {
				f.Foreground = true
				return []Window{f}
			}
			return []Window{chromeAt("YouTube", true), f}
		},
		target: "youtube.com",
	},
}

func timedFixture(t *testing.T, before []Window, after func(time.Duration) []Window) *Manager {
	t.Helper()
	m, l := launchFixture(t)
	// The waits a real Agent uses.
	openWait, settle, settleMax = 4*time.Second, 150*time.Millisecond, 800*time.Millisecond
	l.windows = before
	m.p = &timedBrowser{launchPlatform: l, after: after}
	return m
}

// TestOpenEndsOnceTheBrowserHasTheAddress: a single open, which ends a voice
// command, is done once the browser has the address and is in front. It does
// not wait for the page's title or for the screen to settle.
func TestOpenEndsOnceTheBrowserHasTheAddress(t *testing.T) {
	if testing.Short() {
		t.Skip("times real waits")
	}
	for _, s := range browserScenarios {
		m := timedFixture(t, s.before, s.after)
		started := time.Now()
		out, err := act(m, map[string]any{"action": "open", "target": s.target})
		took := time.Since(started)
		t.Logf("open %s, %s: %v, in_front=%v", s.target, s.name, took.Round(10*time.Millisecond), out["in_front"])
		if err != nil || out["in_front"] != true {
			t.Fatalf("%s: %v %v", s.name, out, err)
		}
		limit := 700 * time.Millisecond
		if s.name == "browser not running" {
			limit = 2 * time.Second // its first window is what it waits for
		}
		if took > limit {
			t.Fatalf("%s took %v, more than %v", s.name, took, limit)
		}
	}
}

// TestOpenInABatchStillWaitsForTheNewTab: keys after open in a batch go to
// the new tab, so there open still waits for it.
func TestOpenInABatchStillWaitsForTheNewTab(t *testing.T) {
	if testing.Short() {
		t.Skip("times real waits")
	}
	s := browserScenarios[1] // another page in front: the title changes when it loads
	m := timedFixture(t, s.before, s.after)
	started := time.Now()
	out, err := act(m, map[string]any{"actions": []any{
		map[string]any{"action": "open", "target": "youtube.com"},
		map[string]any{"action": "wait", "ms": 100},
	}})
	took := time.Since(started)
	if err != nil || out["done"] != true {
		t.Fatalf("batch: %v %v", out, err)
	}
	if took < 1200*time.Millisecond {
		t.Fatalf("the batch went on before the new tab loaded: %v", took)
	}
}
