package desktop

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"
)

// unlockPlatform types into a lock screen that opens for one password, as
// macOS's does, one key at a time, asking before each whether the lock
// screen is still in front. Its lock reason changes only through the
// platform's state. With saver, LockReason says LockScreen but nothing proves
// the session is locked: a screen saver over an unlocked session, or a state
// macOS would not give.
type unlockPlatform struct {
	*fakePlatform
	mu     sync.Mutex
	reason string
	saver  bool
	accept string
	// typed holds the keys that reached the screen in each attempt, and
	// returns how many times Return was pressed.
	typed   []string
	returns int
	// afterKey, when set, runs after each key with the platform held.
	afterKey func(u *unlockPlatform)
}

func (u *unlockPlatform) Locked() bool { return u.LockReason() != "" }
func (u *unlockPlatform) LockReason() string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.reason
}
func (u *unlockPlatform) SessionLocked() bool {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.reason == LockScreen && !u.saver
}
func (u *unlockPlatform) UnlockScreen(password string, locked func() bool) error {
	u.mu.Lock()
	u.typed = append(u.typed, "")
	at := len(u.typed) - 1
	u.mu.Unlock()
	for _, key := range password {
		if !locked() {
			return errNoLongerLocked
		}
		u.mu.Lock()
		u.typed[at] += string(key)
		if u.afterKey != nil {
			u.afterKey(u)
		}
		u.mu.Unlock()
	}
	if !locked() {
		return errNoLongerLocked
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	u.returns++
	if password == u.accept {
		u.reason = ""
	}
	return nil
}

func unlockFixture(t *testing.T, reason string) (*Manager, *unlockPlatform) {
	t.Helper()
	m, f, _ := fixture(t)
	u := &unlockPlatform{fakePlatform: f, reason: reason, accept: "correct horse"}
	m.p = u
	old := unlockWait
	unlockWait = 300 * time.Millisecond
	t.Cleanup(func() { unlockWait = old })
	return m, u
}

func TestUnlockTypesTheOwnersPasswordOnce(t *testing.T) {
	m, u := unlockFixture(t, LockScreen)
	if err := m.CanUnlock(); err != nil {
		t.Fatalf("this user's own lock screen can be unlocked: %v", err)
	}
	wasLocked, err := m.Unlock(context.Background(), "correct horse")
	if err != nil || !wasLocked {
		t.Fatalf("got %v, %v", wasLocked, err)
	}
	if len(u.typed) != 1 || u.typed[0] != "correct horse" {
		t.Fatalf("typed %q", u.typed)
	}
	// Now unlocked: nothing more is typed, and there is nothing to prepare for.
	if wasLocked, err := m.Unlock(context.Background(), "correct horse"); err != nil || wasLocked {
		t.Fatalf("an unlocked screen is left alone, got %v, %v", wasLocked, err)
	}
	if len(u.typed) != 1 {
		t.Fatalf("typed again on an unlocked screen: %q", u.typed)
	}
	if err := m.CanUnlock(); err == nil || !strings.HasPrefix(err.Error(), ErrNotLocked) {
		t.Fatalf("got %v", err)
	}
}

func TestUnlockWithAWrongPasswordIsNotRetried(t *testing.T) {
	m, u := unlockFixture(t, LockScreen)
	_, err := m.Unlock(context.Background(), "tr0ub4dor")
	if err == nil || !strings.HasPrefix(err.Error(), ErrUnlockFailed) {
		t.Fatalf("got %v", err)
	}
	if len(u.typed) != 1 {
		t.Fatalf("a wrong password must be typed once, got %d tries", len(u.typed))
	}
	if strings.Contains(err.Error(), "tr0ub4dor") {
		t.Fatalf("the error must not repeat the password: %v", err)
	}
}

func TestUnlockNeverTypesIntoAnotherSessionOrTheLoginWindow(t *testing.T) {
	for _, reason := range []string{LockOtherUser, LockLoginWindow} {
		m, u := unlockFixture(t, reason)
		if err := m.CanUnlock(); err == nil || !strings.HasPrefix(err.Error(), ErrLocked) {
			t.Fatalf("%s: got %v", reason, err)
		}
		if _, err := m.Unlock(context.Background(), "correct horse"); err == nil || !strings.HasPrefix(err.Error(), ErrLocked) {
			t.Fatalf("%s: got %v", reason, err)
		}
		if len(u.typed) != 0 {
			t.Fatalf("%s: typed %q", reason, u.typed)
		}
	}
}

func TestUnlockNeedsAPlatformThatCanType(t *testing.T) {
	m, f, _ := fixture(t)
	f.locked = true
	if m.Unlockable() {
		t.Fatal("the fake platform cannot type into a lock screen")
	}
	if err := m.CanUnlock(); err == nil || !strings.HasPrefix(err.Error(), ErrUnsupported) {
		t.Fatalf("got %v", err)
	}
	if _, err := m.Unlock(context.Background(), "x"); err == nil || !strings.HasPrefix(err.Error(), ErrUnsupported) {
		t.Fatalf("got %v", err)
	}
}

func TestUnlockStopsWaitingWhenTheOwnerLeaves(t *testing.T) {
	m, _ := unlockFixture(t, LockScreen)
	unlockWait = time.Minute
	ctx, cancel := context.WithCancel(context.Background())
	go func() { time.Sleep(50 * time.Millisecond); cancel() }()
	if _, err := m.Unlock(ctx, "wrong"); err != context.Canceled {
		t.Fatalf("got %v", err)
	}
}

// A screen saver over an unlocked session also reads as LockScreen, as does a
// lock state macOS would not give. Nothing proves a password field is in
// front, so no key is typed: the first would dismiss the screen saver and
// the rest, Return included, would reach the app behind it.
func TestUnlockNeverTypesWithoutProofOfALockScreen(t *testing.T) {
	m, u := unlockFixture(t, LockScreen)
	u.saver = true
	if err := m.CanUnlock(); err == nil || !strings.HasPrefix(err.Error(), ErrNotLocked) {
		t.Fatalf("the owner is not asked for a password: got %v", err)
	}
	wasLocked, err := m.Unlock(context.Background(), "correct horse")
	if err == nil || !strings.HasPrefix(err.Error(), ErrNotLocked) || wasLocked {
		t.Fatalf("got %v, %v", wasLocked, err)
	}
	if len(u.typed) != 0 || u.returns != 0 {
		t.Fatalf("typed %q and pressed Return %d times", u.typed, u.returns)
	}
	if strings.Contains(err.Error(), "correct horse") {
		t.Fatalf("the error must not repeat the password: %v", err)
	}
}

// The lock screen goes while the password is typed: unlocked at the
// computer, or no longer provably in front. Typing stops at once and Return
// is never pressed.
func TestUnlockStopsTypingWhenTheLockScreenGoes(t *testing.T) {
	m, u := unlockFixture(t, LockScreen)
	u.afterKey = func(u *unlockPlatform) {
		if len(u.typed[0]) == 3 {
			u.reason = "" // Touch ID at the computer
		}
	}
	wasLocked, err := m.Unlock(context.Background(), "correct horse")
	if err != nil || !wasLocked {
		t.Fatalf("unlocked at the computer counts as unlocked: got %v, %v", wasLocked, err)
	}
	if u.typed[0] != "cor" || u.returns != 0 {
		t.Fatalf("typed %q and pressed Return %d times", u.typed, u.returns)
	}

	m, u = unlockFixture(t, LockScreen)
	u.afterKey = func(u *unlockPlatform) {
		if len(u.typed[0]) == 3 {
			u.saver = true
		}
	}
	_, err = m.Unlock(context.Background(), "correct horse")
	if err == nil || !strings.HasPrefix(err.Error(), ErrUnlockFailed) || strings.Contains(err.Error(), "correct horse") {
		t.Fatalf("got %v", err)
	}
	if u.typed[0] != "cor" || u.returns != 0 {
		t.Fatalf("typed %q and pressed Return %d times", u.typed, u.returns)
	}
}
