package desktop

import (
	"context"
	"errors"
	"time"
)

// Unlocking this user's own lock screen for the owner, from Live Desktop. The
// password is encrypted in the owner's browser to a key made on this computer
// for one request (one-time secrets), so the Relay forwards only ciphertext;
// it is typed here, never on a clipboard or a command line. An AI reaches it
// only with a password the owner entered for that one unlock
// (screen_actions.go). Another user's session and the login window are never
// unlocked from here.

// UnlockUse reserves a one-time secret for Unlock: no command can read it.
const UnlockUse = "desktop_unlock"

const (
	// ErrUnlockFailed: the password was typed and the screen stayed locked.
	ErrUnlockFailed = "UNLOCK_FAILED"
	// ErrNotLocked: there is nothing to unlock.
	ErrNotLocked = "DESKTOP_NOT_LOCKED"
)

// unlockWait is how long the screen may take to unlock after Return (a
// variable so tests can shorten it).
var unlockWait = 10 * time.Second

const unlockPoll = 100 * time.Millisecond

// screenUnlocker is a platform that can type a password into its own lock
// screen (macOS). It presses Return; the Manager checks the result.
type screenUnlocker interface {
	// SessionLocked is true only on proof that this user's own session is on
	// the screen and locked. A screen saver over an unlocked session, or a
	// state it cannot read, is not proof: keys typed then would reach the app
	// in front, and the password with them.
	SessionLocked() bool
	// UnlockScreen types password into the lock screen and presses Return,
	// asking locked before every key. It returns errNoLongerLocked, with
	// nothing more typed and Return not pressed, once locked says no.
	UnlockScreen(password string, locked func() bool) error
}

// errNoLongerLocked: the lock screen went away while the password was typed.
var errNoLongerLocked = errors.New("the lock screen went away while the password was typed")

// notProvenLocked refuses to type a password the platform cannot prove goes
// into the lock screen: LockScreen also stands for a screen saver over an
// unlocked session, and for a state it could not read.
func notProvenLocked() error {
	return fail(ErrNotLocked, "the screen is not locked: the screen saver may be on, or the lock screen could not be confirmed. Nothing was typed. Try again in a moment, or unlock it at the computer.")
}

// Unlockable reports whether this platform can type into its lock screen.
func (m *Manager) Unlockable() bool {
	_, ok := m.p.(screenUnlocker)
	return ok
}

// CanUnlock says whether the owner can unlock this computer from here now:
// nil while this user's own screen is locked, else why not.
func (m *Manager) CanUnlock() error {
	if err := m.unlockReady(); err != nil {
		return err
	}
	switch reason := m.lockReason(); reason {
	case LockScreen:
		if !m.p.(screenUnlocker).SessionLocked() {
			return notProvenLocked()
		}
		return nil
	case "":
		return fail(ErrNotLocked, "the screen is not locked.")
	default:
		return lockedError(reason)
	}
}

func (m *Manager) unlockReady() error {
	if !m.Unlockable() {
		return fail(ErrUnsupported, "this computer cannot be unlocked from Remote Arc. Unlock it at the computer.")
	}
	if err := m.p.Ready(); err != nil {
		return fail(ErrUnsupported, err.Error())
	}
	return nil
}

// Unlock types the owner's password into this user's lock screen and waits
// for it to unlock. It reports whether the screen was locked when it began;
// an unlocked screen is left alone. The password is never retried, and is
// typed only while the platform proves its lock screen is in front.
func (m *Manager) Unlock(ctx context.Context, password string) (bool, error) {
	return m.unlock(ctx, password, false)
}

// unlock is Unlock; ai is set for the AI's desktop_act, which the owner's
// pause stops even when it comes while the AI waits for the lock.
func (m *Manager) unlock(ctx context.Context, password string, ai bool) (bool, error) {
	if err := m.unlockReady(); err != nil {
		return false, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if ai {
		if err := m.aiPausedErr(); err != nil {
			return false, err
		}
	}
	switch reason := m.lockReason(); reason {
	case "":
		return false, nil
	case LockScreen:
	default:
		return false, lockedError(reason)
	}
	unlocker := m.p.(screenUnlocker)
	if !unlocker.SessionLocked() {
		return false, notProvenLocked()
	}
	if err := unlocker.UnlockScreen(password, unlocker.SessionLocked); err != nil {
		if !errors.Is(err, errNoLongerLocked) {
			return true, fail(ErrUnsupported, "could not type into the lock screen: "+err.Error())
		}
		// Unlocked at the computer while the password was typed: done.
		if m.lockReason() == "" {
			return true, nil
		}
		return true, fail(ErrUnlockFailed, "the lock screen could not be confirmed while the password was typed, so the rest was not typed and Return was not pressed. Nothing was retried. Try again, or unlock it at the computer.")
	}
	deadline := time.Now().Add(unlockWait)
	for {
		if m.lockReason() == "" {
			return true, nil
		}
		if !time.Now().Before(deadline) {
			return true, fail(ErrUnlockFailed, "the computer stayed locked. The password may be wrong; nothing was retried. Try again, or unlock it at the computer.")
		}
		select {
		case <-ctx.Done():
			return true, ctx.Err()
		case <-time.After(unlockPoll):
		}
	}
}
