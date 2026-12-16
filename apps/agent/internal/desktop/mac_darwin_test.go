//go:build darwin

package desktop

import (
	"encoding/json"
	"os"
	"testing"
	"time"
)

// macSession skips unless this test runs in a signed-in Mac session, as the
// macOS CI runners and a developer's Mac do.
func macSession(t *testing.T) *macPlatform {
	t.Helper()
	p := &macPlatform{}
	if err := p.Ready(); err != nil {
		t.Skip(err)
	}
	return p
}

// These scripts need no privacy permission, so they run on CI.
func TestMacReadOnlyScriptsRun(t *testing.T) {
	p := macSession(t)
	displays, err := p.Displays()
	if err != nil || len(displays) == 0 || !displays[0].Primary || displays[0].Bounds.X != 0 || displays[0].Bounds.Y != 0 || displays[0].Bounds.empty() {
		t.Fatalf("displays %+v %v", displays, err)
	}
	if _, err := p.Windows(); err != nil {
		t.Fatal(err)
	}
	if _, _, err := p.Cursor(); err != nil {
		t.Fatal(err)
	}
	out, err := jxa("probe.js", 10*time.Second)
	var granted struct{ Screen, Input bool }
	if err != nil || json.Unmarshal(out, &granted) != nil {
		t.Fatalf("probe %s %v", out, err)
	}
	t.Logf("screen recording %v, accessibility %v", granted.Screen, granted.Input)
	reason := p.LockReason()
	if p.Locked() != (reason != "") {
		t.Fatalf("Locked and LockReason %q disagree", reason)
	}
	t.Logf("lock reason %q", reason)
	// Typing's in-process reads run on a real Mac without failing.
	if windows, err := p.KeyboardWindows(); err == nil {
		front := 0
		for _, w := range windows {
			if w.Foreground {
				front++
			}
		}
		if front > 1 {
			t.Fatalf("one window at most has the keys: %+v", windows)
		}
		t.Logf("keys go to %d of %d windows", front, len(windows))
	} else {
		t.Logf("no window list in-process (%v): windows.js answers", err)
	}
	t.Logf("keys go straight to apps: %v", macKeysGoStraight())
	_ = p.LastUserInput()
	if _, err := jxa("missing.js", time.Second); err == nil {
		t.Fatal("a missing script is an error")
	}
}

// The full check sees the screen and moves the pointer, so it needs both
// permissions and a person who expects it:
//
//	REMOTE_ARC_DESKTOP_MAC_TEST=1 go test ./internal/desktop -run TestMacRealSession -v
func TestMacRealSession(t *testing.T) {
	if os.Getenv("REMOTE_ARC_DESKTOP_MAC_TEST") != "1" {
		t.Skip("set REMOTE_ARC_DESKTOP_MAC_TEST=1 on a Mac to run")
	}
	p := macSession(t)
	if err := p.Start(); err != nil {
		t.Fatal(err)
	}
	displays, _ := p.Displays()
	main := displays[0].Bounds
	shot, err := p.Capture(main)
	if err != nil || shot.Bounds().Dx() != main.W || shot.Bounds().Dy() != main.H {
		t.Fatalf("capture %v %v", shot.Bounds(), err)
	}
	x, y := main.X+main.W/2, main.Y+main.H/2
	sent, err := p.Send([]Step{{Kind: StepMove, X: x, Y: y}, {Kind: StepPause, Pause: 50 * time.Millisecond}}, func() bool { return false })
	if err != nil || sent != 2 {
		t.Fatalf("sent %d %v", sent, err)
	}
	if atX, atY, err := p.Cursor(); err != nil || atX != x || atY != y {
		t.Fatalf("pointer at %d,%d, want %d,%d (%v)", atX, atY, x, y, err)
	}
	if last := p.LastUserInput(); !last.IsZero() && time.Since(last) < time.Second {
		t.Fatalf("the Agent's own input looked like the person's: %v", last)
	}
	windows, err := p.Windows()
	if err != nil || len(windows) == 0 {
		t.Fatalf("windows %v", err)
	}
	t.Logf("%d windows, front %+v", len(windows), windows[0])
}
