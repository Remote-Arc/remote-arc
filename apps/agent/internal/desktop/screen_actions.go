package desktop

import (
	"context"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// The AI locks and unlocks this user's own screen with desktop_act
// (docs/live-computer.md, "Locked computers"). Unlocking types a password the
// owner entered for this one unlock (request_secret with use=unlock): the AI
// holds only the handle, never the password, and each attempt needs the
// owner to enter it again, so the AI cannot try passwords. Neither action
// reaches another user's session or the login window.

// screenActions are the desktop_act actions that need no snapshot: they act
// on the lock screen, which a snapshot never shows the AI.
var screenActions = map[string]bool{"lock": true, "unlock": true}

// lockWait is how long the screen may take to lock (a variable so tests can
// shorten it).
var lockWait = 5 * time.Second

// screenLocker is a platform that can lock this user's screen (macOS).
type screenLocker interface {
	LockScreen() error
	// SessionLocked: as for screenUnlocker. Only a real lock counts as
	// locked; a screen saver over an unlocked session is not one.
	SessionLocked() bool
}

// SetUnlockSecrets gives the Manager the one-time secrets reserved for
// unlocking: take hands out, once, the password the owner entered for a
// handle. Without it the AI cannot unlock. Set it before the first call.
func (m *Manager) SetUnlockSecrets(take func(handle string) (string, error)) {
	m.unlockSecret = take
}

// Lockable reports whether this platform can lock its screen for the AI.
func (m *Manager) Lockable() bool {
	_, ok := m.p.(screenLocker)
	return ok
}

// aiLockedError is the AI's DESKTOP_LOCKED refusal. On this user's own lock
// screen it says how to ask the owner to unlock it.
func (m *Manager) aiLockedError(reason string) error {
	if reason == LockScreen && m.unlockSecret != nil && m.Unlockable() {
		return fail(ErrLocked, "the screen is locked. Ask the owner for their password with request_secret use=unlock (they enter it on a Remote Arc page, never in chat), then call desktop_act action=unlock with that secret. Or ask them to unlock it at the computer or from Live Desktop.")
	}
	return lockedError(reason)
}

// screenAction runs desktop_act action=lock or action=unlock.
func (m *Manager) screenAction(ctx context.Context, args map[string]any) (any, error) {
	if err := m.aiPausedErr(); err != nil {
		return nil, err
	}
	m.noteAICall()
	if protocol.OptionalString(args, "action") == "lock" {
		return m.lockForAI(ctx)
	}
	return m.unlockForAI(ctx, protocol.OptionalString(args, "secret"))
}

func (m *Manager) unlockForAI(ctx context.Context, handle string) (any, error) {
	if handle == "" {
		return nil, fail(ErrInvalidRequest, "unlock needs secret: the handle from request_secret with use=unlock, once the owner has entered their password there. Never pass a password.")
	}
	if m.unlockSecret == nil || !m.Unlockable() {
		return nil, fail(ErrUnsupported, "this computer cannot be unlocked from Remote Arc. Ask the owner to unlock it at the computer.")
	}
	// Taken first: whatever happens next, the password serves this one
	// attempt and is gone from this computer.
	password, err := m.unlockSecret(handle)
	if err != nil {
		return nil, err
	}
	wasLocked, err := m.unlock(ctx, password, true)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"action":      "unlock",
		"done":        true,
		"unlocked":    true,
		"was_locked":  wasLocked,
		"next_action": "Take desktop_snapshot to see the screen before the next step.",
	}, nil
}

func (m *Manager) lockForAI(ctx context.Context) (any, error) {
	wasLocked, err := m.lock(ctx, true)
	if err != nil {
		return nil, err
	}
	return lockedResult(wasLocked), nil
}

// Lock locks this user's own screen and waits until it is locked, for the
// AI (desktop_act action=lock) or the owner (Lock computer in Live Desktop).
// It reports whether the screen was already locked; another user's session
// and the login window are left alone. Only a real lock counts: under a
// screen saver that needs no password, it locks the screen. The owner's own
// screen opened beside another person's is locked and closed (lockOwn).
func (m *Manager) Lock(ctx context.Context) (bool, error) {
	return m.lock(ctx, false)
}

// lock is Lock; ai is set for the AI's desktop_act, which the owner's pause
// stops even when it comes while the AI waits for the lock.
func (m *Manager) lock(ctx context.Context, ai bool) (bool, error) {
	// An Agent with no screen of its own (cmd before-login) has this one.
	if s := m.ownSession(); s != nil && !ai && m.lockReason() == LockOtherUser {
		m.mu.Lock()
		defer m.mu.Unlock()
		return m.lockOwn(ctx, s)
	}
	locker, ok := m.p.(screenLocker)
	if !ok {
		return false, fail(ErrUnsupported, "this computer cannot be locked from Remote Arc. Lock it at the computer.")
	}
	if err := m.p.Ready(); err != nil {
		return false, fail(ErrUnsupported, err.Error())
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if ai {
		if err := m.aiPausedErr(); err != nil {
			return false, err
		}
	}
	switch reason := m.lockReason(); reason {
	case LockScreen:
		if locker.SessionLocked() {
			return true, nil
		}
	case "":
	default:
		return false, lockedError(reason)
	}
	if err := locker.LockScreen(); err != nil {
		return false, fail(ErrUnsupported, "could not lock the screen: "+err.Error())
	}
	deadline := time.Now().Add(lockWait)
	for !locker.SessionLocked() {
		if !time.Now().Before(deadline) {
			return false, fail(ErrUnsupported, "the screen did not lock. Lock it at the computer.")
		}
		select {
		case <-ctx.Done():
			return false, ctx.Err()
		case <-time.After(unlockPoll):
		}
	}
	return false, nil
}

func lockedResult(wasLocked bool) map[string]any {
	return map[string]any{
		"action":      "lock",
		"done":        true,
		"locked":      true,
		"was_locked":  wasLocked,
		"next_action": "The screen is locked: desktop_snapshot and other actions are refused until it is unlocked. To unlock it, ask the owner for their password with request_secret use=unlock, then call desktop_act action=unlock with that secret.",
	}
}
