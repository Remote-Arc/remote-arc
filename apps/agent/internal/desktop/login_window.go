package desktop

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/draw"
	"image/png"
	"time"
)

// The Mac's login window on Live Desktop. While nobody is signed in at the
// screen, this Agent has no screen of its own to capture or type into: after
// a restart it runs before anyone signs in (cmd before-login), and with fast
// user switching its session is in the background. The login window helper
// (internal/loginwindow), which macOS starts as root inside the login
// window's own session, does both for the owner instead: it sends a picture
// of the login window, which goes to Live Desktop like the owner's lock
// screen, and signs the owner in with the password they sealed for that one
// request. Only the owner's own route signs in (SignIn); an AI's unlock is
// still refused at the login window. Another person's session is never shown.

// LoginWindowHelper is the login window helper's client
// (internal/loginwindow.Client).
type LoginWindowHelper interface {
	// Frame is a PNG of the login window, refused once someone has signed in.
	Frame(ctx context.Context) ([]byte, error)
	// SignIn types the owner's password at the login window. It returns once
	// it was typed; whether the owner signed in shows in the console users.
	SignIn(ctx context.Context, password string) error
}

// loginWindowFrameWait bounds one picture from the helper.
const loginWindowFrameWait = 5 * time.Second

// signInWait is how long signing in may take after the password was typed:
// longer than unlocking, because a session starts (a variable so tests can
// shorten it).
var signInWait = 30 * time.Second

// UseLoginWindow lets Live Desktop show the login window and sign the owner
// in through the helper. The Agent sets it on a Mac whose helper serves this
// account.
func (m *Manager) UseLoginWindow(h LoginWindowHelper) {
	m.live.mu.Lock()
	m.live.loginWindow = h
	m.live.mu.Unlock()
}

func (m *Manager) loginWindowHelper() LoginWindowHelper {
	m.live.mu.Lock()
	defer m.live.mu.Unlock()
	return m.live.loginWindow
}

// helperServes: this Agent has no screen of its own (it runs before anyone
// signs in), and the login window helper serves its account. Live Desktop
// then shows the login window, or says who is at the screen, and the owner
// can sign in; nothing else on the screen can be used.
func (m *Manager) helperServes() bool {
	if m.loginWindowHelper() == nil {
		return false
	}
	var reason *Unavailable
	return errors.As(m.p.Ready(), &reason) && reason.Code == UnavailableNotConsole
}

// loginWindowPictures: Live Desktop shows the login window from the
// helper's pictures, or this Agent has no screen of its own. No video is
// offered or sent then (VideoAvailable, VideoStart). Without the helper, or
// with the owner's own session on the screen, it is false, and video is
// offered as on any signed-in computer.
func (m *Manager) loginWindowPictures() bool {
	if m.loginWindowHelper() == nil {
		return false
	}
	return m.helperServes() || m.lockReason() == LockLoginWindow
}

// ready is nil when the desktop tools can run, else why not: at the login
// window, the screen is locked; elsewhere, this computer cannot serve them.
func (m *Manager) ready() error {
	err := m.p.Ready()
	if err == nil {
		return nil
	}
	if m.helperServes() {
		return lockedError(m.lockReason())
	}
	return fail(ErrUnsupported, err.Error())
}

// liveReady: Live Desktop can start, on this user's own screen or, with
// helperServes, at the login window.
func (m *Manager) liveReady() bool {
	if m.helperServes() {
		return true
	}
	return m.p.Ready() == nil && m.p.Start() == nil
}

// loginWindowFrame is the login window as a live frame marked
// lock "login_window", or a locked frame when the helper has no picture.
func (m *Manager) loginWindowFrame() map[string]any {
	helper := m.loginWindowHelper()
	ctx, cancel := context.WithTimeout(context.Background(), loginWindowFrameWait)
	defer cancel()
	data, err := helper.Frame(ctx)
	if err != nil {
		return liveLocked(LockLoginWindow)
	}
	pixels, err := decodeRGBA(data)
	if err != nil {
		return liveLocked(LockLoginWindow)
	}
	display := Rect{W: pixels.Bounds().Dx(), H: pixels.Bounds().Dy()}
	return m.liveSend(pixels, display, 0, 1, nil, LockLoginWindow, 0, 0, errNoPointer)
}

// errNoPointer: the login window's picture comes without the pointer.
var errNoPointer = errors.New("no pointer at the login window")

func decodeRGBA(data []byte) (*image.RGBA, error) {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if rgba, ok := img.(*image.RGBA); ok && rgba.Bounds().Min == (image.Point{}) {
		return rgba, nil
	}
	b := img.Bounds()
	rgba := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(rgba, rgba.Bounds(), img, b.Min, draw.Src)
	return rgba, nil
}

// CanSignIn is nil while the login window is on the screen and the helper
// can sign the owner in, or while another person is at the screen and the
// owner can open their own session beside them (own_session.go), else why
// not.
func (m *Manager) CanSignIn() error {
	reason := m.lockReason()
	if m.ownWanted(reason) {
		return nil
	}
	if m.loginWindowHelper() == nil {
		return fail(ErrUnsupported, "this computer cannot sign in from Remote Arc. Sign in at the computer.")
	}
	switch reason {
	case LockLoginWindow:
		return nil
	case "":
		return fail(ErrNotLocked, "someone is already signed in at the screen.")
	default:
		return lockedError(reason)
	}
}

// CanOwnerUnlock is nil when the owner's password can sign in at the login
// window or unlock this user's lock screen, else why not. An Agent with no
// screen of its own can only sign in.
func (m *Manager) CanOwnerUnlock() error {
	err := m.CanSignIn()
	if err == nil || m.helperServes() {
		return err
	}
	return m.CanUnlock()
}

// SignIn signs the owner in at the login window with their password, typed
// by the helper, and waits until their session is on the screen; while
// another person is at the screen, it opens the owner's own session beside
// theirs instead (signInOwn). The password is never retried. Only the
// owner's own route calls it.
func (m *Manager) SignIn(ctx context.Context, password string) error {
	if err := m.CanSignIn(); err != nil {
		return err
	}
	if m.ownWanted(m.lockReason()) {
		return m.signInOwn(ctx, password)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.loginWindowHelper().SignIn(ctx, password); err != nil {
		return fail(ErrUnlockFailed, "could not type at the login window: "+err.Error())
	}
	deadline := time.Now().Add(signInWait)
	for {
		if m.lockReason() == "" {
			return nil
		}
		if !time.Now().Before(deadline) {
			return fail(ErrUnlockFailed, "the computer stayed at its login window. The password may be wrong; nothing was retried. Try again, or sign in at the computer.")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(unlockPoll):
		}
	}
}
