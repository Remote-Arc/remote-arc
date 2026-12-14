package desktop

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// ownerSecrets stands in for the Agent's one-time secrets: each handle the
// owner entered a password for is handed out once.
type ownerSecrets struct {
	values map[string]string
	taken  []string
}

func (s *ownerSecrets) take(handle string) (string, error) {
	s.taken = append(s.taken, handle)
	value, ok := s.values[handle]
	if !ok {
		return "", errors.New("SECRET_NOT_FOUND: no secret " + handle)
	}
	delete(s.values, handle)
	return value, nil
}

const ownerHandle = "sec_hhhhhhhhhhhhhhhhhhhhhhhh"

func aiUnlockFixture(t *testing.T, reason string) (*Manager, *unlockPlatform, *ownerSecrets) {
	t.Helper()
	m, u := unlockFixture(t, reason)
	s := &ownerSecrets{values: map[string]string{ownerHandle: "correct horse"}}
	m.SetUnlockSecrets(s.take)
	return m, u, s
}

func screenCall(m *Manager, args map[string]any) (map[string]any, error) {
	out, err := m.Call(context.Background(), "desktop_act", args, enabled)
	result, _ := out.(map[string]any)
	return result, err
}

func TestAIUnlockTypesThePasswordTheOwnerEnteredOnce(t *testing.T) {
	m, u, s := aiUnlockFixture(t, LockScreen)
	// Locked, the AI is told how to ask the owner, and sees nothing.
	if _, err := m.Call(context.Background(), "desktop_snapshot", map[string]any{}, enabled); err == nil ||
		!strings.HasPrefix(err.Error(), ErrLocked) || !strings.Contains(err.Error(), "request_secret use=unlock") {
		t.Fatalf("got %v", err)
	}
	// No snapshot is needed: the AI cannot see the lock screen.
	out, err := screenCall(m, map[string]any{"action": "unlock", "secret": ownerHandle})
	if err != nil {
		t.Fatal(err)
	}
	if out["unlocked"] != true || out["was_locked"] != true || m.lockReason() != "" {
		t.Fatalf("got %v, reason %q", out, m.lockReason())
	}
	if len(u.typed) != 1 || u.typed[0] != "correct horse" {
		t.Fatalf("typed %q", u.typed)
	}
	// The handle served once: the AI cannot type it again.
	u.reason = LockScreen
	if _, err := screenCall(m, map[string]any{"action": "unlock", "secret": ownerHandle}); err == nil || !strings.HasPrefix(err.Error(), "SECRET_NOT_FOUND") {
		t.Fatalf("got %v", err)
	}
	if len(u.typed) != 1 || len(s.taken) != 2 {
		t.Fatalf("typed %q after taking %v", u.typed, s.taken)
	}
}

func TestAIUnlockNeedsAnOwnersSecretNeverAPassword(t *testing.T) {
	m, u, s := aiUnlockFixture(t, LockScreen)
	for _, args := range []map[string]any{
		{"action": "unlock"},
		{"action": "unlock", "text": "correct horse"},
	} {
		if _, err := screenCall(m, args); err == nil || !strings.HasPrefix(err.Error(), ErrInvalidRequest) {
			t.Fatalf("%v: got %v", args, err)
		}
	}
	// A wrong password is typed once and never retried; the error does not
	// repeat it.
	s.values[ownerHandle] = "tr0ub4dor"
	_, err := screenCall(m, map[string]any{"action": "unlock", "secret": ownerHandle})
	if err == nil || !strings.HasPrefix(err.Error(), ErrUnlockFailed) || strings.Contains(err.Error(), "tr0ub4dor") {
		t.Fatalf("got %v", err)
	}
	if len(u.typed) != 1 {
		t.Fatalf("typed %q", u.typed)
	}
	// Without the Agent's secrets there is nothing to unlock with.
	m.SetUnlockSecrets(nil)
	if _, err := screenCall(m, map[string]any{"action": "unlock", "secret": ownerHandle}); err == nil || !strings.HasPrefix(err.Error(), ErrUnsupported) {
		t.Fatalf("got %v", err)
	}
}

func TestAIUnlockFollowsTheOwnersSwitchAndPause(t *testing.T) {
	m, u, s := aiUnlockFixture(t, LockScreen)
	args := map[string]any{"action": "unlock", "secret": ownerHandle}
	if _, err := m.Call(context.Background(), "desktop_act", args, protocol.Policy{}); err == nil || !strings.HasPrefix(err.Error(), ErrDisabled) {
		t.Fatalf("got %v", err)
	}
	m.PauseAI()
	if _, err := screenCall(m, args); err == nil || !strings.HasPrefix(err.Error(), ErrAIPaused) {
		t.Fatalf("got %v", err)
	}
	if _, err := screenCall(m, map[string]any{"action": "lock"}); err == nil || !strings.HasPrefix(err.Error(), ErrAIPaused) {
		t.Fatalf("got %v", err)
	}
	if len(s.taken) != 0 || len(u.typed) != 0 {
		t.Fatalf("a refused unlock must not take the secret (%v) or type (%q)", s.taken, u.typed)
	}
}

func TestAIUnlockNeverTypesIntoAnotherSessionOrTheLoginWindow(t *testing.T) {
	for _, reason := range []string{LockOtherUser, LockLoginWindow} {
		m, u, _ := aiUnlockFixture(t, reason)
		if _, err := screenCall(m, map[string]any{"action": "unlock", "secret": ownerHandle}); err == nil || !strings.HasPrefix(err.Error(), ErrLocked) {
			t.Fatalf("%s: got %v", reason, err)
		}
		if len(u.typed) != 0 {
			t.Fatalf("%s: typed %q", reason, u.typed)
		}
		if _, err := screenCall(m, map[string]any{"action": "lock"}); err == nil {
			t.Fatalf("%s: there is no screen of this user's to lock", reason)
		}
	}
}

// lockPlatform locks like macOS's Control-Command-Q, unless stuck.
type lockPlatform struct {
	*unlockPlatform
	presses int
	stuck   bool
}

func (l *lockPlatform) LockScreen() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.presses++
	if !l.stuck {
		l.reason = LockScreen
		l.saver = false
	}
	return nil
}

func TestAILocksTheScreen(t *testing.T) {
	m, u, _ := aiUnlockFixture(t, "")
	l := &lockPlatform{unlockPlatform: u}
	m.p = l
	out, err := screenCall(m, map[string]any{"action": "lock"})
	if err != nil {
		t.Fatal(err)
	}
	if out["locked"] != true || out["was_locked"] != false || m.lockReason() != LockScreen || l.presses != 1 {
		t.Fatalf("got %v, reason %q, %d presses", out, m.lockReason(), l.presses)
	}
	if !strings.Contains(out["next_action"].(string), "request_secret use=unlock") {
		t.Fatalf("the AI is told how to unlock it again: %v", out["next_action"])
	}
	// Already locked: nothing is pressed again.
	if out, err := screenCall(m, map[string]any{"action": "lock"}); err != nil || out["was_locked"] != true || l.presses != 1 {
		t.Fatalf("got %v, %v, %d presses", out, err, l.presses)
	}
	// And the AI can unlock it with the owner's secret.
	if out, err := screenCall(m, map[string]any{"action": "unlock", "secret": ownerHandle}); err != nil || out["unlocked"] != true {
		t.Fatalf("got %v, %v", out, err)
	}
}

func TestAILockSaysWhenTheScreenDidNotLock(t *testing.T) {
	m, u, _ := aiUnlockFixture(t, "")
	m.p = &lockPlatform{unlockPlatform: u, stuck: true}
	old := lockWait
	lockWait = 200 * time.Millisecond
	t.Cleanup(func() { lockWait = old })
	if _, err := screenCall(m, map[string]any{"action": "lock"}); err == nil || !strings.HasPrefix(err.Error(), ErrUnsupported) {
		t.Fatalf("got %v", err)
	}
	// A platform that cannot lock says so at once.
	m2, _, _ := fixture(t)
	if m2.Lockable() {
		t.Fatal("the fake platform cannot lock")
	}
	if _, err := screenCall(m2, map[string]any{"action": "lock"}); err == nil || !strings.HasPrefix(err.Error(), ErrUnsupported) {
		t.Fatalf("got %v", err)
	}
}

// Under a screen saver that needs no password the session is not locked,
// though it reads as LockScreen: Lock locks it, and says it was not locked.
func TestLockLocksUnderAScreenSaver(t *testing.T) {
	for _, ai := range []bool{true, false} {
		m, u, _ := aiUnlockFixture(t, LockScreen)
		u.saver = true
		l := &lockPlatform{unlockPlatform: u}
		m.p = l
		var wasLocked bool
		if ai {
			out, err := screenCall(m, map[string]any{"action": "lock"})
			if err != nil {
				t.Fatal(err)
			}
			wasLocked = out["was_locked"] == true
		} else {
			var err error
			if wasLocked, err = m.Lock(context.Background()); err != nil {
				t.Fatal(err)
			}
		}
		if wasLocked || l.presses != 1 || !l.SessionLocked() {
			t.Fatalf("ai %v: was_locked %v, %d presses, locked %v", ai, wasLocked, l.presses, l.SessionLocked())
		}
	}
	// Still a screen saver after Control-Command-Q: it did not lock.
	m, u, _ := aiUnlockFixture(t, LockScreen)
	u.saver = true
	m.p = &lockPlatform{unlockPlatform: u, stuck: true}
	old := lockWait
	lockWait = 200 * time.Millisecond
	t.Cleanup(func() { lockWait = old })
	if _, err := screenCall(m, map[string]any{"action": "lock"}); err == nil || !strings.HasPrefix(err.Error(), ErrUnsupported) {
		t.Fatalf("got %v", err)
	}
}

// The owner pauses the AI after its unlock or lock was let in, before it
// acts: the pause wins, and nothing is typed or pressed.
func TestAIScreenActionsStopForAPauseThatCameWhileTheyWaited(t *testing.T) {
	m, u, s := aiUnlockFixture(t, LockScreen)
	take := s.take
	m.SetUnlockSecrets(func(handle string) (string, error) {
		m.PauseAI() // between the AI's first check and its turn at the screen
		return take(handle)
	})
	if _, err := screenCall(m, map[string]any{"action": "unlock", "secret": ownerHandle}); err == nil || !strings.HasPrefix(err.Error(), ErrAIPaused) {
		t.Fatalf("got %v", err)
	}
	if len(u.typed) != 0 {
		t.Fatalf("typed %q while paused", u.typed)
	}
	m.ResumeAI()
	u.reason = ""
	l := &lockPlatform{unlockPlatform: u}
	m.p = l
	m.ctl.pausing.Store(true)
	if _, err := m.lock(context.Background(), true); err == nil || !strings.HasPrefix(err.Error(), ErrAIPaused) {
		t.Fatalf("got %v", err)
	}
	m.ctl.pausing.Store(false)
	if l.presses != 0 {
		t.Fatalf("pressed %d times while paused", l.presses)
	}
	// The owner's own Lock computer is not the AI, and is not paused.
	m.PauseAI()
	if _, err := m.Lock(context.Background()); err != nil || l.presses != 1 {
		t.Fatalf("got %v, %d presses", err, l.presses)
	}
}
