package desktop

// Why the screen cannot be used, and what is sent instead. A locked frame
// carries no pixels; a refusal says why, so the owner and the AI know whether
// to unlock, switch back to their own account or sign in.

// Why a computer is locked, in a locked frame ("lock") and in DESKTOP_LOCKED
// refusals. Keep in step with DESKTOP_LOCK_REASONS in
// packages/protocol/src/desktop-view.ts.
const (
	// LockScreen: this user's own screen is locked, the screen saver runs, or
	// a secure system prompt is shown.
	LockScreen = "screen"
	// LockOtherUser: another user is signed in at the screen (fast user
	// switching). Nothing of their session is ever captured or sent.
	LockOtherUser = "other_user"
	// LockLoginWindow: nobody is signed in at the screen.
	LockLoginWindow = "login_window"
)

// lockReasoner is a platform that can tell why it is locked. Others are
// LockScreen whenever Locked is true.
type lockReasoner interface {
	// LockReason is "" when the screen can be used, else a Lock constant.
	LockReason() string
}

// lockReason says why the screen cannot be used now (a Lock constant), or "".
func (m *Manager) lockReason() string {
	if r, ok := m.p.(lockReasoner); ok {
		return r.LockReason()
	}
	if m.p.Locked() {
		return LockScreen
	}
	return ""
}

// lockedError is the DESKTOP_LOCKED refusal for a lock reason.
func lockedError(reason string) error {
	switch reason {
	case LockOtherUser:
		return fail(ErrLocked, "another person is signed in at this computer's screen, so it cannot be seen or used from here. Ask the user to switch back to their own account at the computer.")
	case LockLoginWindow:
		return fail(ErrLocked, "this computer is at its login window, with nobody signed in. Ask the user to sign in at the computer.")
	}
	return fail(ErrLocked, "the computer is locked or showing a secure system prompt. Ask the user to unlock it.")
}

// liveLocked is a locked frame that says why (a Lock constant).
func liveLocked(reason string) map[string]any {
	if reason == "" {
		reason = LockScreen
	}
	msg := liveStatus(LiveStateLocked)
	msg["lock"] = reason
	return msg
}

// remoteLockedError refuses the owner's mouse and keyboard from Live Desktop
// while the screen is locked: a password typed there would cross the Relay
// as plain keys, so this user's own lock screen is unlocked with Unlock, and
// the login window signed in at with Sign in, which encrypt it, where the
// computer offers them.
func remoteLockedError(reason string, unlockable, signIn bool) error {
	if reason == LockLoginWindow && signIn {
		return fail(ErrLocked, "the computer is at its login window. Use Sign in in Live Desktop, or sign in at the computer.")
	}
	if reason == LockScreen && unlockable {
		return fail(ErrLocked, "the screen is locked. Use Unlock in Live Desktop, or unlock it at the computer.")
	}
	if reason == LockScreen {
		return fail(ErrLocked, "the computer is locked. Unlock it at the computer.")
	}
	return lockedError(reason)
}
