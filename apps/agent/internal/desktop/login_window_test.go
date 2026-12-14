package desktop

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeLoginWindow is the login window helper: it shows a picture, and the
// owner's session starts when it types the owner's password.
type fakeLoginWindow struct {
	mu       sync.Mutex
	picture  []byte
	frameErr error
	frames   int
	typed    []string
	accept   string
	signedIn func()
}

func (h *fakeLoginWindow) Frame(context.Context) ([]byte, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.frames++
	return h.picture, h.frameErr
}

func (h *fakeLoginWindow) SignIn(_ context.Context, password string) error {
	h.mu.Lock()
	h.typed = append(h.typed, password)
	ok := password == h.accept
	h.mu.Unlock()
	if ok {
		h.signedIn()
	}
	return nil
}

// beforeLoginPlatform is a Mac Agent with no window server session of its
// own, as before anyone signs in, whose console says who is at the screen.
type beforeLoginPlatform struct {
	*fakePlatform
	mu       sync.Mutex
	reason   string
	notReady error
}

func (b *beforeLoginPlatform) Ready() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.notReady
}
func (b *beforeLoginPlatform) Locked() bool { return b.LockReason() != "" }
func (b *beforeLoginPlatform) LockReason() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.reason
}
func (b *beforeLoginPlatform) set(reason string) {
	b.mu.Lock()
	b.reason = reason
	b.mu.Unlock()
}

func loginPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.NRGBA{R: uint8(x), G: 40, B: uint8(y), A: 255})
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// beforeLoginFixture is the Agent at boot: nobody signed in, and the helper
// serving this account. Nothing may be captured from a screen it lacks.
func beforeLoginFixture(t *testing.T) (*Manager, *beforeLoginPlatform, *fakeLoginWindow) {
	t.Helper()
	m, f, _ := fixture(t)
	f.onCapture = func() { t.Error("captured a screen this Agent has no session for") }
	p := &beforeLoginPlatform{
		fakePlatform: f,
		reason:       LockLoginWindow,
		notReady:     &Unavailable{UnavailableNotConsole, "no window server session"},
	}
	m.p = p
	h := &fakeLoginWindow{picture: loginPNG(t, 320, 200), accept: "correct horse"}
	h.signedIn = func() { p.set("") }
	m.UseLoginWindow(h)
	old := signInWait
	signInWait = 300 * time.Millisecond
	t.Cleanup(func() { signInWait = old })
	return m, p, h
}

func TestBeforeLoginLiveDesktopShowsTheLoginWindowFromTheHelper(t *testing.T) {
	m, p, h := beforeLoginFixture(t)
	if !m.Available() || m.UnavailableCode() != "" || !m.liveReady() {
		t.Fatalf("with the helper, Live Desktop is offered before anyone signs in: available %v, code %q", m.Available(), m.UnavailableCode())
	}
	msg := m.liveFrame()
	if msg["state"] != LiveStateLive || msg["lock"] != LockLoginWindow || msg["data"] == nil {
		t.Fatalf("the login window's picture, marked as the login window: %v", msg)
	}
	if msg["width"] != 320 || msg["height"] != 200 {
		t.Fatalf("the helper's picture size: %v x %v", msg["width"], msg["height"])
	}
	if h.frames != 1 {
		t.Fatalf("one picture asked of the helper, got %d", h.frames)
	}

	// The helper has no picture: the view says where the computer is.
	h.frameErr = errors.New("helper not running")
	if msg := m.liveFrame(); msg["state"] != LiveStateLocked || msg["lock"] != LockLoginWindow || msg["data"] != nil {
		t.Fatalf("no picture from the helper: %v", msg)
	}
	h.frameErr, h.picture = nil, []byte("not a png")
	if msg := m.liveFrame(); msg["state"] != LiveStateLocked || msg["data"] != nil {
		t.Fatalf("an unreadable picture is not sent: %v", msg)
	}

	// Another person signed in at the screen: never shown, never asked for.
	h.picture, h.frames = loginPNG(t, 320, 200), 0
	p.set(LockOtherUser)
	if msg := m.liveFrame(); msg["state"] != LiveStateLocked || msg["lock"] != LockOtherUser || msg["data"] != nil {
		t.Fatalf("another person's session: %v", msg)
	}
	if h.frames != 0 {
		t.Fatal("the helper was asked for a picture while another person had the screen")
	}

	// The owner signed in: this Agent hands over and sends nothing.
	p.set("")
	if msg := m.liveFrame(); msg != nil {
		t.Fatalf("after the owner signed in, nothing is sent from here: %v", msg)
	}
}

func TestBeforeLoginDesktopToolsAreLockedAndOtherwiseUnavailable(t *testing.T) {
	m, p, _ := beforeLoginFixture(t)
	_, err := m.Call(context.Background(), "desktop_snapshot", map[string]any{}, enabled)
	if err == nil || !strings.HasPrefix(err.Error(), ErrLocked+":") {
		t.Fatalf("an AI's desktop tools at the login window: %v", err)
	}

	// Without the helper, or for another reason, nothing is offered.
	m.UseLoginWindow(nil)
	if m.Available() || m.UnavailableCode() != UnavailableNotConsole || m.liveReady() {
		t.Fatalf("no helper: available %v, code %q", m.Available(), m.UnavailableCode())
	}
	if _, err := m.Call(context.Background(), "desktop_snapshot", map[string]any{}, enabled); err == nil || !strings.HasPrefix(err.Error(), ErrUnsupported+":") {
		t.Fatalf("no helper: %v", err)
	}
	m.UseLoginWindow(&fakeLoginWindow{})
	p.notReady = &Unavailable{UnavailableOther, "screencapture is missing"}
	if m.Available() || m.helperServes() {
		t.Fatal("the helper serves only an Agent without a session, not a broken one")
	}
}

func TestOwnerSignsInAtTheLoginWindowOnce(t *testing.T) {
	m, p, h := beforeLoginFixture(t)
	if err := m.CanSignIn(); err != nil {
		t.Fatalf("the login window can be signed in at: %v", err)
	}
	if err := m.SignIn(context.Background(), "correct horse"); err != nil {
		t.Fatalf("the owner's password signs in: %v", err)
	}
	if len(h.typed) != 1 || h.typed[0] != "correct horse" || p.LockReason() != "" {
		t.Fatalf("typed %q, reason %q", h.typed, p.LockReason())
	}
	// Signed in: nothing more is typed.
	if err := m.SignIn(context.Background(), "correct horse"); err == nil || !strings.HasPrefix(err.Error(), ErrNotLocked+":") || len(h.typed) != 1 {
		t.Fatalf("already signed in: %v, typed %d", err, len(h.typed))
	}
}

func TestAWrongPasswordAtTheLoginWindowIsNotRetried(t *testing.T) {
	m, p, h := beforeLoginFixture(t)
	err := m.SignIn(context.Background(), "wrong")
	if err == nil || !strings.HasPrefix(err.Error(), ErrUnlockFailed+":") || !strings.Contains(err.Error(), "login window") {
		t.Fatalf("a wrong password: %v", err)
	}
	if len(h.typed) != 1 || p.LockReason() != LockLoginWindow {
		t.Fatalf("typed %d times, reason %q", len(h.typed), p.LockReason())
	}
}

func TestSignInTypesOnlyAtTheLoginWindow(t *testing.T) {
	m, p, h := beforeLoginFixture(t)
	for reason, code := range map[string]string{LockOtherUser: ErrLocked, LockScreen: ErrLocked, "": ErrNotLocked} {
		p.set(reason)
		if err := m.CanSignIn(); err == nil || !strings.HasPrefix(err.Error(), code+":") {
			t.Fatalf("%q: can sign in: %v", reason, err)
		}
		if err := m.SignIn(context.Background(), "correct horse"); err == nil || !strings.HasPrefix(err.Error(), code+":") {
			t.Fatalf("%q: sign in: %v", reason, err)
		}
	}
	if len(h.typed) != 0 {
		t.Fatalf("typed at %d screens that were not the login window", len(h.typed))
	}

	// An AI's unlock never signs in: it only types into a lock screen.
	p.set(LockLoginWindow)
	if _, err := m.Unlock(context.Background(), "correct horse"); err == nil || len(h.typed) != 0 {
		t.Fatalf("an AI's unlock at the login window: %v, typed %d", err, len(h.typed))
	}

	m.UseLoginWindow(nil)
	if err := m.CanSignIn(); err == nil || !strings.HasPrefix(err.Error(), ErrUnsupported+":") {
		t.Fatalf("no helper: %v", err)
	}
}

func TestTheOwnersSwitchedOutSessionShowsTheLoginWindowFromTheHelper(t *testing.T) {
	// With fast user switching the owner's session is in the background:
	// its Agent is ready, and the login window comes from the helper.
	m, f, _ := fixture(t)
	f.onCapture = func() { t.Error("captured the login window from the owner's session") }
	p := &beforeLoginPlatform{fakePlatform: f, reason: LockLoginWindow}
	m.p = p
	h := &fakeLoginWindow{picture: loginPNG(t, 64, 48)}
	m.UseLoginWindow(h)
	if msg := m.liveFrame(); msg["state"] != LiveStateLive || msg["lock"] != LockLoginWindow || h.frames != 1 {
		t.Fatalf("the login window from the helper: %v", msg)
	}
	p.set(LockOtherUser)
	if msg := m.liveFrame(); msg["state"] != LiveStateLocked || msg["lock"] != LockOtherUser || h.frames != 1 {
		t.Fatalf("another person at the screen: %v", msg)
	}
}

func TestTheOwnersPasswordIsAskedForOnlyWhereItCanBeUsed(t *testing.T) {
	m, p, _ := beforeLoginFixture(t)
	if err := m.CanOwnerUnlock(); err != nil {
		t.Fatalf("at the login window: %v", err)
	}
	// With no screen of its own, this Agent says who is at the screen.
	for reason, code := range map[string]string{LockOtherUser: ErrLocked, "": ErrNotLocked} {
		p.set(reason)
		if err := m.CanOwnerUnlock(); err == nil || !strings.HasPrefix(err.Error(), code+":") {
			t.Fatalf("%q: %v", reason, err)
		}
	}
	// In the owner's session, their own lock screen is unlocked as before.
	u, _ := unlockFixture(t, LockScreen)
	u.UseLoginWindow(&fakeLoginWindow{})
	if err := u.CanOwnerUnlock(); err != nil {
		t.Fatalf("the owner's lock screen: %v", err)
	}
}
