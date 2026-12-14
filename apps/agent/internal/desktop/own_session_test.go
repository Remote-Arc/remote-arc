package desktop

import (
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/screensharing"
)

// fakeOwn is the owner's own session as Screen Sharing shows it: a picture,
// and a lock screen that the right password and Return unlock.
type fakeOwn struct {
	mu      sync.Mutex
	picture *image.RGBA
	number  uint64
	events  []string
	typed   string
	unlock  func(typed string) // runs at Return with what was typed
	onKey   func(keysym uint32, down bool)
	done    chan struct{}
	closed  bool
}

func newFakeOwn(w, h int) *fakeOwn {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = 0x80
	}
	return &fakeOwn{picture: img, number: 1, done: make(chan struct{})}
}

func (o *fakeOwn) Wait(context.Context) error { return nil }
func (o *fakeOwn) Done() <-chan struct{}      { return o.done }
func (o *fakeOwn) Frame(after uint64) (*image.RGBA, uint64) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.number <= after {
		return nil, after
	}
	img := image.NewRGBA(o.picture.Rect)
	copy(img.Pix, o.picture.Pix)
	return img, o.number
}
func (o *fakeOwn) Size() (int, int) { return o.picture.Rect.Dx(), o.picture.Rect.Dy() }
func (o *fakeOwn) Pointer(x, y int, buttons byte) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.events = append(o.events, fmt.Sprintf("pointer %d,%d %d", x, y, buttons))
	return nil
}
func (o *fakeOwn) Key(keysym uint32, down bool) error {
	o.mu.Lock()
	o.events = append(o.events, fmt.Sprintf("key %#x %t", keysym, down))
	unlock, typed, onKey := o.unlock, o.typed, o.onKey
	o.mu.Unlock()
	if keysym == screensharing.KeyReturn && down && unlock != nil {
		unlock(typed)
	}
	if onKey != nil {
		onKey(keysym, down)
	}
	return nil
}
func (o *fakeOwn) Type(text string) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.typed += text
	o.events = append(o.events, "type")
	return nil
}
func (o *fakeOwn) Close() error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.closed {
		o.closed = true
		close(o.done)
	}
	return nil
}
func (o *fakeOwn) isClosed() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.closed
}

// waitClosed waits for the session to be closed, which happens in the
// background.
func (o *fakeOwn) waitClosed(t *testing.T, why string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !o.isClosed() {
		if time.Now().After(deadline) {
			t.Fatal("still open " + why)
		}
		time.Sleep(5 * time.Millisecond)
	}
}
func (o *fakeOwn) log() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return append([]string{}, o.events...)
}

// ownPlatformFake is this account's Agent while another person is at the
// screen: its own session's lock state is read from the console users.
type ownPlatformFake struct {
	*beforeLoginPlatform
	sessionMu     sync.Mutex
	sessionLocked bool
	sessionKnown  bool
}

func (p *ownPlatformFake) SessionScreenLocked() (bool, bool) {
	p.sessionMu.Lock()
	defer p.sessionMu.Unlock()
	return p.sessionLocked, p.sessionKnown
}

func (p *ownPlatformFake) setSession(locked, known bool) {
	p.sessionMu.Lock()
	p.sessionLocked, p.sessionKnown = locked, known
	p.sessionMu.Unlock()
}

// ownFixture: another person is at the screen; this Agent (before login,
// so it has no screen of its own) can open the owner's own session.
func ownFixture(t *testing.T, s *fakeOwn) (*Manager, *ownPlatformFake, *[]string) {
	t.Helper()
	m, p, _ := beforeLoginFixture(t)
	p.set(LockOtherUser)
	o := &ownPlatformFake{beforeLoginPlatform: p}
	m.p = o
	opened := &[]string{}
	m.UseOwnSession(func(_ context.Context, password string) (OwnSession, error) {
		*opened = append(*opened, password)
		if password != "correct horse" {
			return nil, fmt.Errorf("%w: no", screensharing.ErrRejected)
		}
		o.setSession(false, true)
		return s, nil
	})
	oldSettle, oldWait := ownSettle, unlockWait
	ownSettle, unlockWait = time.Millisecond, 300*time.Millisecond
	t.Cleanup(func() {
		ownSettle, unlockWait = oldSettle, oldWait
		m.closeOwnSession()
	})
	return m, o, opened
}

func TestOwnersUnlockOpensTheirOwnScreenBesideAnotherPerson(t *testing.T) {
	s := newFakeOwn(64, 40)
	m, _, opened := ownFixture(t, s)
	if !m.OwnSessionOffered() || m.CanSignIn() != nil || m.CanOwnerUnlock() != nil {
		t.Fatalf("Unlock opens the owner's own screen: sign in %v, owner unlock %v", m.CanSignIn(), m.CanOwnerUnlock())
	}
	// Before it is open, nothing of the screen is shown.
	if msg := m.liveFrame(); msg["state"] != LiveStateLocked || msg["lock"] != LockOtherUser || msg["data"] != nil {
		t.Fatalf("another person's session is not shown: %v", msg)
	}
	if err := m.SignIn(context.Background(), "correct horse"); err != nil {
		t.Fatal(err)
	}
	if len(*opened) != 1 || !OwnSessionOpen() {
		t.Fatalf("opened %d times, open %v", len(*opened), OwnSessionOpen())
	}
	if strings.Contains(strings.Join(s.log(), " "), "type") {
		t.Fatal("typed on a session that was not locked")
	}
	msg := m.liveFrame()
	if msg["state"] != LiveStateLive || msg["lock"] != nil && msg["lock"] != "" || msg["data"] == nil {
		t.Fatalf("the owner's own screen is shown: %v", msg)
	}
	if msg["width"] != 64 || msg["height"] != 40 {
		t.Fatalf("its own size: %v x %v", msg["width"], msg["height"])
	}

	// The owner's mouse and keyboard reach it, not this computer's screen.
	drainControl(m)
	m.RemoteInput("s1", 1, map[string]any{"kind": "click", "x": 0.5, "y": 0.5, "display": 0.0})
	m.RemoteInput("s1", 2, map[string]any{"kind": "key", "key": "a", "down": true})
	m.RemoteInput("s1", 3, map[string]any{"kind": "key", "key": "a", "down": false})
	m.RemoteInput("s1", 4, map[string]any{"kind": "text", "text": "Hi"})
	if refused := drainControl(m); len(refused) != 0 {
		t.Fatalf("input refused: %v", refused)
	}
	want := []string{"pointer 32,20 0", "pointer 32,20 1", "pointer 32,20 0", "key 0x61 true", "key 0x61 false", "type", "type"}
	if got := s.log(); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("events %q, want %q", got, want)
	}
	if s.typed != "Hi" {
		t.Fatalf("typed %q", s.typed)
	}

	// An AI's desktop tools stay refused: another person is at the screen.
	if _, err := m.Call(context.Background(), "desktop_snapshot", map[string]any{}, enabled); err == nil || !strings.HasPrefix(err.Error(), ErrLocked+":") {
		t.Fatalf("an AI's snapshot: %v", err)
	}
}

func TestOwnScreenOnItsLockScreenIsUnlockedWithTheSamePasswordOnce(t *testing.T) {
	s := newFakeOwn(32, 20)
	m, o, _ := ownFixture(t, s)
	m.UseOwnSession(func(_ context.Context, password string) (OwnSession, error) {
		o.setSession(true, true) // an existing session, switched out and locked
		return s, nil
	})
	s.unlock = func(typed string) {
		if typed == "correct horse" {
			o.setSession(false, true)
		}
	}
	if err := m.SignIn(context.Background(), "correct horse"); err != nil {
		t.Fatal(err)
	}
	if s.typed != "correct horse" || strings.Count(strings.Join(s.log(), " "), "type") != 1 {
		t.Fatalf("typed %q in %v", s.typed, s.log())
	}
	if msg := m.liveFrame(); msg["state"] != LiveStateLive || msg["lock"] == LockScreen {
		t.Fatalf("unlocked: %v", msg)
	}
}

func TestOwnScreenThatStaysLockedIsNotRetriedAndTakesNoKeys(t *testing.T) {
	s := newFakeOwn(32, 20)
	m, o, _ := ownFixture(t, s)
	m.UseOwnSession(func(context.Context, string) (OwnSession, error) {
		o.setSession(true, true)
		return s, nil
	})
	err := m.SignIn(context.Background(), "correct horse")
	if err == nil || !strings.HasPrefix(err.Error(), ErrUnlockFailed+":") || !strings.Contains(err.Error(), "nothing was retried") {
		t.Fatalf("a lock screen that stays: %v", err)
	}
	if strings.Count(strings.Join(s.log(), " "), "type") != 1 {
		t.Fatalf("typed more than once: %v", s.log())
	}
	// Its lock screen is shown, marked as one, so Unlock is offered again.
	if msg := m.liveFrame(); msg["state"] != LiveStateLive || msg["lock"] != LockScreen || msg["data"] == nil {
		t.Fatalf("its lock screen: %v", msg)
	}
	// No key reaches it: a password typed there would cross the Relay.
	drainControl(m)
	before := len(s.log())
	m.RemoteInput("s1", 1, map[string]any{"kind": "text", "text": "secret"})
	refused := drainControl(m)
	if len(s.log()) != before || len(refused) != 1 || !strings.Contains(refused[0]["error"].(string), "Unlock") {
		t.Fatalf("keys on its lock screen: sent %v, refused %v", s.log()[before:], refused)
	}
	// Unknown lock state counts as locked too.
	o.setSession(false, false)
	m.RemoteInput("s1", 2, map[string]any{"kind": "key", "key": "a", "down": true})
	if len(s.log()) != before {
		t.Fatal("a key went to a session whose lock state is unknown")
	}
}

func TestARefusedPasswordOpensNothingAndSaysSo(t *testing.T) {
	s := newFakeOwn(32, 20)
	m, _, opened := ownFixture(t, s)
	err := m.SignIn(context.Background(), "wrong")
	if err == nil || !strings.HasPrefix(err.Error(), ErrUnlockFailed+":") || !strings.Contains(err.Error(), "did not accept") {
		t.Fatalf("a refused password: %v", err)
	}
	if len(*opened) != 1 || m.ownSession() != nil || OwnSessionOpen() {
		t.Fatalf("opened %d, session %v", len(*opened), m.ownSession())
	}
	for _, c := range []struct {
		err  error
		code string
	}{
		{screensharing.ErrNoOwnSession, ErrUnsupported},
		{screensharing.ErrNoAccountSignIn, ErrUnsupported},
		{errors.New("connection reset"), ErrUnlockFailed},
	} {
		if got := ownOpenError(c.err); !strings.HasPrefix(got.Error(), c.code+":") {
			t.Fatalf("%v: %v", c.err, got)
		}
	}
}

func TestOwnScreenClosesWhenNoLongerNeeded(t *testing.T) {
	s := newFakeOwn(32, 20)
	m, o, _ := ownFixture(t, s)
	if err := m.SignIn(context.Background(), "correct horse"); err != nil {
		t.Fatal(err)
	}
	// The owner came back to the screen: the usual path takes over.
	o.set("")
	m.liveFrame()
	if m.ownSession() != nil || OwnSessionOpen() {
		t.Fatal("still shown after the owner came back to the screen")
	}
	s.waitClosed(t, "after the owner came back to the screen")

	// A connection that ended is forgotten.
	s2 := newFakeOwn(32, 20)
	m.UseOwnSession(func(context.Context, string) (OwnSession, error) { return s2, nil })
	o.set(LockOtherUser)
	if err := m.SignIn(context.Background(), "correct horse"); err != nil {
		t.Fatal(err)
	}
	_ = s2.Close()
	if msg := m.liveFrame(); msg["state"] != LiveStateLocked || msg["lock"] != LockOtherUser || OwnSessionOpen() {
		t.Fatalf("after its connection ended: %v", msg)
	}

	// Nobody watched for ownLinger: closed.
	s3 := newFakeOwn(32, 20)
	m.UseOwnSession(func(context.Context, string) (OwnSession, error) { return s3, nil })
	old := ownLinger
	ownLinger = 20 * time.Millisecond
	t.Cleanup(func() { ownLinger = old })
	if err := m.SignIn(context.Background(), "correct horse"); err != nil {
		t.Fatal(err)
	}
	m.ownIdle()
	s3.waitClosed(t, "after nobody watched")
}

func TestOwnScreenIsNotOfferedWithoutAnotherPersonAtTheScreen(t *testing.T) {
	s := newFakeOwn(32, 20)
	m, o, opened := ownFixture(t, s)
	o.set(LockLoginWindow)
	if err := m.SignIn(context.Background(), "wrong"); err == nil || len(*opened) != 0 {
		t.Fatalf("at the login window the helper signs in, not Screen Sharing: %v, opened %d", err, len(*opened))
	}
	m.UseOwnSession(nil)
	o.set(LockOtherUser)
	if err := m.CanSignIn(); err == nil || !strings.HasPrefix(err.Error(), ErrLocked+":") || m.OwnSessionOffered() {
		t.Fatalf("not offered: %v", err)
	}
}

func TestOwnScreenPictureMasksProtectedWindowsWhereTheyAreListed(t *testing.T) {
	s := newFakeOwn(2000, 500)
	m, o, _ := ownFixture(t, s)
	if err := m.SignIn(context.Background(), "correct horse"); err != nil {
		t.Fatal(err)
	}
	img, masked := m.ownPicture(s)
	if masked != 1 || img.RGBAAt(1500, 100) != (color.RGBA{40, 40, 46, 255}) || img.RGBAAt(10, 10) == (color.RGBA{40, 40, 46, 255}) {
		t.Fatalf("the 1Password window is painted over: masked %d", masked)
	}
	_ = o
}

// ownLockerFake is a Mac, which can lock its own screen. While another
// person is at the screen, this computer's screen is never locked from here.
type ownLockerFake struct {
	*ownPlatformFake
	locks int
}

func (l *ownLockerFake) LockScreen() error   { l.locks++; return nil }
func (l *ownLockerFake) SessionLocked() bool { return false }

func TestOwnersLockLocksAndClosesTheirOwnScreenButNotForTheAI(t *testing.T) {
	s := newFakeOwn(32, 20)
	m, o, _ := ownFixture(t, s)
	l := &ownLockerFake{ownPlatformFake: o}
	m.p = l
	oldWait := lockWait
	lockWait = 10 * time.Second
	t.Cleanup(func() { lockWait = oldWait })
	ctx := context.Background()
	// Nothing of the owner's is open: the other person's session is left alone.
	if _, err := m.Lock(ctx); err == nil || l.locks != 0 {
		t.Fatalf("Lock with nothing open: %v, locked %d times", err, l.locks)
	}
	if err := m.SignIn(ctx, "correct horse"); err != nil {
		t.Fatal(err)
	}
	// The AI cannot lock or close it.
	if _, err := m.lock(ctx, true); err == nil {
		t.Fatal("the AI locked it")
	}
	if len(s.log()) != 0 || s.isClosed() {
		t.Fatalf("the AI reached the owner's screen: %v, closed %v", s.log(), s.isClosed())
	}
	// The owner's Lock presses Control-Command-Q there, and its lock screen comes up.
	s.onKey = func(keysym uint32, down bool) {
		if keysym == 'q' && down {
			o.setSession(true, true)
		}
	}
	started := time.Now()
	wasLocked, err := m.Lock(ctx)
	if err != nil || wasLocked {
		t.Fatalf("Lock: was locked %v, %v", wasLocked, err)
	}
	if waited := time.Since(started); waited > lockWait/2 {
		t.Fatalf("waited %v after its lock screen came up", waited)
	}
	want := []string{"key 0xffe3 true", "key 0xffeb true", "key 0x71 true", "key 0x71 false", "key 0xffeb false", "key 0xffe3 false"}
	if got := s.log(); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("keys %q, want %q", got, want)
	}
	if l.locks != 0 {
		t.Fatal("locked the screen the other person is using")
	}
	// It is closed: nothing is shown, and it opens again only with the password.
	s.waitClosed(t, "after Lock")
	if msg := m.liveFrame(); msg["state"] != LiveStateLocked || msg["lock"] != LockOtherUser || msg["data"] != nil {
		t.Fatalf("after Lock: %v", msg)
	}
	if OwnSessionOpen() {
		t.Fatal("still counted as open")
	}
}

func TestOwnScreenThatDoesNotLockIsClosedAnyway(t *testing.T) {
	s := newFakeOwn(32, 20)
	m, o, _ := ownFixture(t, s)
	m.p = &ownLockerFake{ownPlatformFake: o}
	oldWait := lockWait
	lockWait = 50 * time.Millisecond
	t.Cleanup(func() { lockWait = oldWait })
	if err := m.SignIn(context.Background(), "correct horse"); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Lock(context.Background()); err != nil {
		t.Fatal(err)
	}
	s.waitClosed(t, "when its lock screen did not come up")
}
