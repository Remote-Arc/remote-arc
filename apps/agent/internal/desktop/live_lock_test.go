package desktop

import (
	"image/color"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// lockScreenPlatform is a Mac-like platform: its own lock screen can be
// shown once its display is woken, and it can type into it.
type lockScreenPlatform struct {
	*unlockPlatform
	woken atomic.Int32
}

func (l *lockScreenPlatform) WakeDisplay() error {
	l.woken.Add(1)
	return nil
}

func (l *lockScreenPlatform) setReason(reason string) {
	l.mu.Lock()
	l.reason = reason
	l.mu.Unlock()
}

func lockScreenFixture(t *testing.T, reason string) (*Manager, *lockScreenPlatform, *time.Time) {
	t.Helper()
	m, f, clock := fixture(t)
	l := &lockScreenPlatform{unlockPlatform: &unlockPlatform{fakePlatform: f, reason: reason}}
	m.p = l
	m.now = func() time.Time { return *clock }
	return m, l, clock
}

func TestLiveDesktopShowsTheOwnersOwnLockScreenOnceSettled(t *testing.T) {
	m, l, clock := lockScreenFixture(t, LockScreen)
	captures := 0
	l.onCapture = func() { captures++ }
	// Just locked: the lock animation can still show the desktop.
	if msg := m.liveFrame(); msg["state"] != LiveStateLocked || msg["lock"] != LockScreen || captures != 0 {
		t.Fatalf("a screen that has just locked is not captured: %v (%d captures)", msg, captures)
	}
	*clock = clock.Add(lockScreenSettle)
	msg := m.liveFrame()
	if msg["state"] != LiveStateLive || msg["lock"] != LockScreen || msg["data"] == nil || captures != 1 {
		t.Fatalf("a settled lock screen is shown, marked as the lock screen: %v", msg)
	}
	deadline := time.Now().Add(time.Second)
	for l.woken.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if l.woken.Load() != 1 {
		t.Fatal("the display is woken so the lock screen shows")
	}
	// The display is not woken again on every frame.
	*clock = clock.Add(time.Second)
	m.live.lastFrameHash = 0
	m.liveFrame()
	time.Sleep(20 * time.Millisecond)
	if l.woken.Load() != 1 {
		t.Fatalf("woken %d times within %v", l.woken.Load(), lockScreenWakeEvery)
	}
}

func TestLiveDesktopDropsALockScreenCaptureThatChangedHands(t *testing.T) {
	m, l, clock := lockScreenFixture(t, LockScreen)
	m.liveFrame()
	*clock = clock.Add(lockScreenSettle)
	captures := 0
	// Unlocked while the capture ran: it may show the unmasked desktop.
	l.onCapture = func() { captures++; l.setReason("") }
	if msg := m.liveFrame(); msg != nil || captures != 1 {
		t.Fatalf("a capture that unlocked meanwhile is dropped: %v", msg)
	}
	// Another user switched in while the capture ran.
	l.setReason(LockScreen)
	l.onCapture = func() { l.setReason(LockOtherUser) }
	msg := m.liveFrame()
	if msg["state"] != LiveStateLocked || msg["lock"] != LockOtherUser || msg["data"] != nil {
		t.Fatalf("another user's session is never sent: %v", msg)
	}
}

func TestLiveDesktopNeverCapturesAnotherSessionOrTheLoginWindow(t *testing.T) {
	for _, reason := range []string{LockOtherUser, LockLoginWindow} {
		m, l, clock := lockScreenFixture(t, reason)
		captures := 0
		l.onCapture = func() { captures++ }
		for i := 0; i < 3; i++ {
			msg := m.liveFrame()
			if msg["state"] != LiveStateLocked || msg["lock"] != reason || captures != 0 {
				t.Fatalf("%s: %v (%d captures)", reason, msg, captures)
			}
			*clock = clock.Add(lockScreenSettle)
		}
		if l.woken.Load() != 0 {
			t.Fatalf("%s: the display is not woken", reason)
		}
	}
}

func TestOwnerInputOnTheLockScreenPointsToUnlock(t *testing.T) {
	m, l, _ := lockScreenFixture(t, LockScreen)
	drainControl(m)
	m.RemoteInput("s1", 1, map[string]any{"kind": "text", "text": "hunter2"})
	if len(l.sent) != 0 {
		t.Fatalf("keys typed in Live Desktop never reach the lock screen: %+v", l.sent)
	}
	refused := drainControl(m)
	if len(refused) != 1 || !strings.Contains(refused[0]["error"].(string), "Use Unlock") {
		t.Fatalf("the owner is pointed to Unlock: %v", refused)
	}
	l.setReason(LockOtherUser)
	m.RemoteInput("s1", 2, map[string]any{"kind": "move", "x": 0.1, "y": 0.1, "display": 0.0})
	refused = drainControl(m)
	if len(refused) != 1 || !strings.Contains(refused[0]["error"].(string), "another person") {
		t.Fatalf("another user's session says so: %v", refused)
	}
	// At the login window, with the helper there, the owner is pointed to
	// Sign in; without it, to the computer.
	l.setReason(LockLoginWindow)
	m.RemoteInput("s1", 3, map[string]any{"kind": "text", "text": "hunter2"})
	if refused = drainControl(m); len(refused) != 1 || !strings.Contains(refused[0]["error"].(string), "sign in at the computer") || strings.Contains(refused[0]["error"].(string), "Use Sign in") {
		t.Fatalf("no helper: %v", refused)
	}
	m.UseLoginWindow(&fakeLoginWindow{})
	m.RemoteInput("s1", 4, map[string]any{"kind": "text", "text": "hunter2"})
	if refused = drainControl(m); len(refused) != 1 || !strings.Contains(refused[0]["error"].(string), "Use Sign in") {
		t.Fatalf("the owner is pointed to Sign in: %v", refused)
	}
	if len(l.sent) != 0 {
		t.Fatalf("nothing typed at the login window: %+v", l.sent)
	}
}

// The owner's own lock screen shows in full: loginwindow's window is the
// picture, and the owner sees every other window too. An AI's picture of the
// unlocked screen still paints loginwindow's windows (Force Quit, for
// example) and the vault over.
func TestLockScreenShowsTheOwnerTheWholeScreen(t *testing.T) {
	m, l, _ := lockScreenFixture(t, LockScreen)
	display := l.displays[0].Bounds
	l.windows = []Window{
		{Handle: 7, Title: "loginwindow", App: lockScreenApp, Bounds: display},
		{Handle: 2, Title: "Vault - 1Password", App: "1password.exe", Bounds: Rect{1300, 0, 600, 400}},
	}
	painted := func(pixels interface{ RGBAAt(x, y int) color.RGBA }, x, y int) bool {
		return pixels.RGBAAt(x, y) == color.RGBA{40, 40, 46, 255}
	}
	pixels, masked, err := m.captureMaskedAs(display, l.windows, LockScreen, forOwner)
	if err != nil || len(masked) != 0 || painted(pixels, 10, 10) || painted(pixels, 1400, 100) {
		t.Fatalf("lock screen: masked %v, err %v, lock screen painted %v, vault painted %v",
			masked, err, painted(pixels, 10, 10), painted(pixels, 1400, 100))
	}
	// Unlocked, an AI's picture paints loginwindow's windows (Force Quit,
	// for example) and the vault over.
	l.setReason("")
	pixels, masked, err = m.captureMaskedAs(display, l.windows, "", forAI)
	if err != nil || len(masked) != 2 || !painted(pixels, 10, 10) || !painted(pixels, 1400, 100) {
		t.Fatalf("unlocked: masked %v, err %v, loginwindow painted %v", masked, err, painted(pixels, 10, 10))
	}
}
