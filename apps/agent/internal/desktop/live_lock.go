package desktop

import (
	"time"
)

// The owner's own lock screen on Live Desktop (macOS). While this user's
// screen is locked, a viewer sees what a person at the computer sees: the
// clock, their picture and the password field, so they know it is locked and
// can unlock it (unlock.go). Nothing of the session shows, because the lock
// screen covers it. It is captured only once the screen has stayed locked for
// lockScreenSettle, so the lock animation, which can still show the desktop,
// never is; a capture is dropped if the screen unlocked or changed hands
// meanwhile (captureMaskedAs). Another user's session and the login window
// are never captured. An AI is still refused while the screen is locked.

const (
	// lockScreenApp owns the macOS lock screen's windows. It is a protected
	// app everywhere else (blockedApps), so only the lock screen shows it.
	lockScreenApp    = "loginwindow"
	lockScreenSettle = 2 * time.Second
	// lockScreenWakeEvery keeps the display on while the owner watches;
	// WakeDisplay holds it for longer than this.
	lockScreenWakeEvery = 8 * time.Second
)

// displayWaker is a platform whose own lock screen can be shown on Live
// Desktop once its display is on (macOS).
type displayWaker interface {
	WakeDisplay() error
}

// liveLockGate says why the screen cannot be used ("" when it can) and
// whether this frame may show the lock screen instead.
func (m *Manager) liveLockGate() (string, bool) {
	reason := m.lockReason()
	m.live.mu.Lock()
	defer m.live.mu.Unlock()
	if reason != LockScreen {
		m.live.lockSince = time.Time{}
		return reason, false
	}
	if _, ok := m.p.(displayWaker); !ok {
		return reason, false
	}
	now := m.now()
	if m.live.lockSince.IsZero() {
		m.live.lockSince = now
	}
	if now.Sub(m.live.lockSince) < lockScreenSettle {
		return reason, false
	}
	if now.Sub(m.live.wokeAt) >= lockScreenWakeEvery {
		m.live.wokeAt = now
		go func() { _ = m.p.(displayWaker).WakeDisplay() }()
	}
	return reason, true
}
