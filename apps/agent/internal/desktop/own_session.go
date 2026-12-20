package desktop

import (
	"context"
	"errors"
	"image"
	"sync"
	"sync/atomic"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/screensharing"
)

// Live Desktop's last resort on a Mac that several people share. While
// another person is at the screen (LockOtherUser), this account's own
// session has no screen to capture: it is switched out or, after a restart,
// does not exist yet. The Mac's Screen Sharing can open it on a display of
// its own beside theirs ("log in as yourself"), which takes this account's
// password. The owner gives it once, with Unlock in Live Desktop, sealed to
// this computer as for unlocking. The Agent opens the session with it and,
// when the session comes up on its lock screen, types that same password
// there, which Screen Sharing has just accepted. Live Desktop then shows the
// session, and the owner's mouse and keyboard reach it over the same
// connection, until nobody has watched for ownLinger. The other person's
// session is never asked for or shown. Only the owner's route opens it, and
// an AI's desktop tools stay refused while another person is at the screen.

// OwnSession is this account's own session opened through Screen Sharing
// (screensharing.Own).
type OwnSession interface {
	// Wait returns once the first picture came and input is taken.
	Wait(ctx context.Context) error
	Done() <-chan struct{}
	// Frame is a copy of the newest picture and its number, or nil when
	// none is newer than after.
	Frame(after uint64) (*image.RGBA, uint64)
	Size() (int, int)
	Pointer(x, y int, buttons byte) error
	Key(keysym uint32, down bool) error
	Type(text string) error
	Close() error
}

// OwnSessionOpener opens this account's own session with its password.
type OwnSessionOpener func(ctx context.Context, password string) (OwnSession, error)

// sessionLockReader is a platform that can read whether this account's own
// session is locked while it is switched out (macOS console users).
type sessionLockReader interface {
	// SessionScreenLocked: ok when this account has a session, and then
	// whether its screen is locked.
	SessionScreenLocked() (locked, ok bool)
}

var (
	// ownLinger keeps the session open after the last viewer left, so
	// coming back soon needs no password.
	ownLinger = 2 * time.Minute
	// ownOpenWait bounds opening the session until its first picture.
	ownOpenWait = 30 * time.Second
	// ownSettle lets a lock screen that just came up take keys.
	ownSettle = time.Second
)

// ownOpen counts the own sessions open in this process: the before-login
// Agent keeps running while it shows one (OwnSessionOpen).
var ownOpen atomic.Int32

// OwnSessionOpen reports whether this process shows an own session now.
func OwnSessionOpen() bool { return ownOpen.Load() > 0 }

type ownState struct {
	mu      sync.Mutex
	open    OwnSessionOpener
	session OwnSession
	// picture is the newest picture, masked, and number its number.
	picture *image.RGBA
	masked  []map[string]any
	number  uint64
	// x, y and buttons are the pointer as last sent; moved once it was.
	x, y    int
	moved   bool
	buttons byte
	// idle counts Live Desktop endings, so only the last one closes.
	idle int
}

// UseOwnSession lets Live Desktop open this account's own session while
// another person is at the screen. The Agent sets it on a Mac.
func (m *Manager) UseOwnSession(open OwnSessionOpener) {
	m.own.mu.Lock()
	m.own.open = open
	m.own.mu.Unlock()
}

// OwnSessionOffered reports whether the owner can open their own session
// from Live Desktop while another person is at the screen.
func (m *Manager) OwnSessionOffered() bool {
	if m == nil {
		return false
	}
	m.own.mu.Lock()
	defer m.own.mu.Unlock()
	return m.own.open != nil
}

// ownSession is the open session, or nil. One whose connection ended is
// forgotten.
func (m *Manager) ownSession() OwnSession {
	m.own.mu.Lock()
	defer m.own.mu.Unlock()
	s := m.own.session
	if s == nil {
		return nil
	}
	select {
	case <-s.Done():
		m.forgetOwnLocked()
		return nil
	default:
		return s
	}
}

func (m *Manager) setOwnSession(s OwnSession) {
	m.own.mu.Lock()
	defer m.own.mu.Unlock()
	m.forgetOwnLocked()
	m.own.session = s
	ownOpen.Add(1)
}

// forgetOwnLocked closes and forgets the session, if any.
func (m *Manager) forgetOwnLocked() {
	if m.own.session == nil {
		return
	}
	go func(s OwnSession) { _ = s.Close() }(m.own.session)
	m.own.session, m.own.picture, m.own.masked, m.own.number = nil, nil, nil, 0
	m.own.moved, m.own.buttons = false, 0
	ownOpen.Add(-1)
}

func (m *Manager) closeOwnSession() {
	m.own.mu.Lock()
	m.forgetOwnLocked()
	m.own.mu.Unlock()
}

// ownIdle closes the session ownLinger after Live Desktop ended, unless it
// started again.
func (m *Manager) ownIdle() {
	m.own.mu.Lock()
	m.own.idle++
	idle := m.own.idle
	m.own.mu.Unlock()
	time.AfterFunc(ownLinger, func() {
		m.live.mu.Lock()
		running := m.live.running
		m.live.mu.Unlock()
		m.own.mu.Lock()
		if !running && idle == m.own.idle {
			m.forgetOwnLocked()
		}
		m.own.mu.Unlock()
	})
}

// ownLocked reads whether this account's session is locked: ok false when
// that cannot be read, which counts as locked.
func (m *Manager) ownLocked() (locked, ok bool) {
	r, has := m.p.(sessionLockReader)
	if !has {
		return false, false
	}
	return r.SessionScreenLocked()
}

// ownWanted: another person is at the screen and the owner can open their
// own session beside them.
func (m *Manager) ownWanted(reason string) bool {
	return reason == LockOtherUser && m.OwnSessionOffered()
}

// signInOwn opens the owner's own session with their password, or uses the
// open one, and unlocks it when it shows its lock screen. The password is
// typed at most once and never retried.
func (m *Manager) signInOwn(ctx context.Context, password string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.ownSession()
	if s == nil {
		m.own.mu.Lock()
		open := m.own.open
		m.own.mu.Unlock()
		wait, cancel := context.WithTimeout(ctx, ownOpenWait)
		defer cancel()
		opened, err := open(wait, password)
		if err != nil {
			return ownOpenError(err)
		}
		if err := opened.Wait(wait); err != nil {
			_ = opened.Close()
			return fail(ErrUnlockFailed, "your own screen did not come up: "+err.Error()+". Try again, or sign in at the computer.")
		}
		m.setOwnSession(opened)
		s = opened
	}
	locked, ok := m.ownLocked()
	if !ok || !locked {
		return nil
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(ownSettle):
	}
	if err := typeAndReturn(s, password); err != nil {
		return fail(ErrUnlockFailed, "could not type on your own screen's lock screen: "+err.Error())
	}
	deadline := time.Now().Add(unlockWait)
	for {
		if locked, ok := m.ownLocked(); ok && !locked {
			return nil
		}
		if !time.Now().Before(deadline) {
			return fail(ErrUnlockFailed, "your own screen stayed on its lock screen. The password may be wrong; nothing was retried. Try again, or unlock it at the computer.")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(unlockPoll):
		}
	}
}

// ownLockKeys lock a Mac's screen: Control-Command-Q.
var ownLockKeys = []uint32{ownKeysyms["ctrl"], ownKeysyms["win"], 'q'}

// lockOwn locks the owner's own screen opened beside another person's
// (signInOwn) with Control-Command-Q, waits for its lock screen, and closes
// it. Closed, it opens again only with the password, so the owner's Lock is
// done even if the keys did not lock it in time. It reports that it was not
// locked before; the AI never gets here.
func (m *Manager) lockOwn(ctx context.Context, s OwnSession) (bool, error) {
	defer m.closeOwnSession()
	if pressKeys(s, ownLockKeys) != nil {
		return false, nil
	}
	deadline := time.Now().Add(lockWait)
	for {
		if locked, ok := m.ownLocked(); (ok && locked) || !time.Now().Before(deadline) {
			return false, nil
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(unlockPoll):
		}
	}
}

// pressKeys presses keys down in order and lets them go in reverse, letting
// go of every key it pressed even when one failed.
func pressKeys(s OwnSession, keys []uint32) error {
	var err error
	pressed := 0
	for _, key := range keys {
		if err = s.Key(key, true); err != nil {
			break
		}
		pressed++
	}
	for i := pressed - 1; i >= 0; i-- {
		if up := s.Key(keys[i], false); err == nil {
			err = up
		}
	}
	return err
}

func typeAndReturn(s OwnSession, password string) error {
	if err := s.Type(password); err != nil {
		return err
	}
	if err := s.Key(screensharing.KeyReturn, true); err != nil {
		return err
	}
	return s.Key(screensharing.KeyReturn, false)
}

// ownOpenError explains why the session did not open.
func ownOpenError(err error) error {
	switch {
	case errors.Is(err, screensharing.ErrRejected):
		return fail(ErrUnlockFailed, "this Mac did not accept the password. Nothing was retried. Try again, or sign in at the computer.")
	case errors.Is(err, screensharing.ErrNoAccountSignIn), errors.Is(err, screensharing.ErrNoOwnSession):
		return fail(ErrUnsupported, "this Mac's Screen Sharing did not offer you a screen of your own. Turn on Screen Sharing in System Settings > General > Sharing, or switch to your account at the computer.")
	case errors.Is(err, screensharing.ErrUnsupported):
		return fail(ErrUnsupported, "the password has a character that cannot be typed from here. Sign in at the computer.")
	}
	return fail(ErrUnlockFailed, "could not open your own screen: "+err.Error())
}

// ownLiveFrame is the own session's picture while one is open and another
// person is at the screen, marked as a lock screen while it is locked. ok is
// false otherwise; a session no longer needed is closed.
func (m *Manager) ownLiveFrame(reason string) (map[string]any, bool) {
	s := m.ownSession()
	if s == nil {
		return nil, false
	}
	if reason != LockOtherUser {
		// This account came back to the screen, or nobody is at it.
		m.closeOwnSession()
		return nil, false
	}
	m.stopStream()
	pixels, masked := m.ownPicture(s)
	if pixels == nil {
		return liveLocked(LockOtherUser), true
	}
	lock := ""
	if locked, ok := m.ownLocked(); !ok || locked {
		lock = LockScreen
	}
	x, y, cursorErr := m.ownPointer()
	display := Rect{W: pixels.Rect.Dx(), H: pixels.Rect.Dy()}
	return m.liveSend(pixels, display, 0, 1, masked, lock, x, y, cursorErr), true
}

// ownPicture is the newest picture with protected windows painted over,
// where this Agent can list the session's windows. It cannot before this
// account signed in at the computer (cmd before-login), and then the
// picture goes only to the owner, who opened it with their password.
func (m *Manager) ownPicture(s OwnSession) (*image.RGBA, []map[string]any) {
	m.own.mu.Lock()
	after := m.own.number
	m.own.mu.Unlock()
	img, number := s.Frame(after)
	if img != nil {
		var masked []map[string]any
		if windows, err := m.p.Windows(); err == nil {
			whole := Rect{W: img.Rect.Dx(), H: img.Rect.Dy()}
			masked = maskedLive(whole, maskWindows(img, whole, windows, forOwner))
		}
		m.own.mu.Lock()
		if m.own.session == s {
			m.own.picture, m.own.masked, m.own.number = img, masked, number
		}
		m.own.mu.Unlock()
	}
	m.own.mu.Lock()
	defer m.own.mu.Unlock()
	return m.own.picture, m.own.masked
}

// ownPointer is where the owner's pointer was last sent in the session.
func (m *Manager) ownPointer() (int, int, error) {
	m.own.mu.Lock()
	defer m.own.mu.Unlock()
	if !m.own.moved {
		return 0, 0, errNoPointer
	}
	return m.own.x, m.own.y, nil
}

// ownInput is the platform the owner's input goes to while an own session
// shows, or nil. A locked one takes none: its password is typed with Unlock,
// sealed, never as keys through the Relay.
func (m *Manager) ownInput() (platform, error) {
	s := m.ownSession()
	if s == nil {
		return nil, nil
	}
	if locked, ok := m.ownLocked(); !ok || locked {
		return nil, remoteLockedError(LockScreen, true, false)
	}
	return &ownPlatform{base: m.p, s: s, st: &m.own}, nil
}
