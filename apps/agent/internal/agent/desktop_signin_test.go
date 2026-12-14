package agent

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktop"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// loginScreen is a Mac at its login window, seen by the owner's Agent
// started before anyone signed in: it has no screen of its own, and the
// login window helper signs the owner in when it types their password.
type loginScreen struct {
	ownerScreen
	reason string
}

func (s *loginScreen) Ready() error {
	return &desktop.Unavailable{Code: desktop.UnavailableNotConsole, Reason: "no window server session"}
}
func (s *loginScreen) LockReason() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reason
}
func (s *loginScreen) Locked() bool { return s.LockReason() != "" }

type loginHelper struct {
	mu     sync.Mutex
	screen *loginScreen
	typed  []string
}

func (h *loginHelper) Frame(context.Context) ([]byte, error) { return nil, nil }
func (h *loginHelper) SignIn(_ context.Context, password string) error {
	h.mu.Lock()
	h.typed = append(h.typed, password)
	h.mu.Unlock()
	if password == h.screen.password {
		h.screen.mu.Lock()
		h.screen.reason = ""
		h.screen.mu.Unlock()
	}
	return nil
}

// After a restart the owner signs in from Live Desktop with a password
// sealed for that one sign-in; an AI's unlock never signs in.
func TestOwnerSignsInAtTheLoginWindowWithAPasswordSealedForIt(t *testing.T) {
	a := secretAgent(t, "managed")
	screen := &loginScreen{ownerScreen: ownerScreen{password: "owner pw"}, reason: desktop.LockLoginWindow}
	helper := &loginHelper{screen: screen}
	a.Desktop = desktop.NewOn(screen)
	a.Desktop.SetUnlockSecrets(a.takeUnlockSecret)
	a.Desktop.UseLoginWindow(helper)
	ctx := context.Background()

	capabilities := a.desktopCapabilities()
	for _, want := range []string{"desktop_view_v1", "desktop_unlock_v1"} {
		if !slices.Contains(capabilities, want) {
			t.Fatalf("capabilities %v lack %s", capabilities, want)
		}
	}
	if a.desktopUnavailable() != "" {
		t.Fatalf("Live Desktop is served at the login window: %q", a.desktopUnavailable())
	}

	// An AI cannot sign in, with or without a secret.
	ai := protocol.Policy{DesktopControlEnabled: true}
	if _, err := a.dispatch(ctx, protocol.Call{Tool: "desktop_act", Arguments: map[string]any{"action": "unlock", "secret": "sec_aaaaaaaaaaaaaaaaaaaaaaaa"}, Policy: ai}, nil); err == nil || !strings.HasPrefix(err.Error(), "DESKTOP_LOCKED") {
		t.Fatalf("an AI's unlock at the login window: %v", err)
	}
	if _, err := a.dispatch(ctx, protocol.Call{Tool: desktop.UnlockUse, Arguments: map[string]any{"action": "prepare", "handle": "sec_bbbbbbbbbbbbbbbbbbbbbbbb"}, Policy: ai}, nil); err == nil || !strings.HasPrefix(err.Error(), "DESKTOP_UNLOCK_OWNER_ONLY") {
		t.Fatalf("an AI's call on the owner's route: %v", err)
	}

	call := func(args map[string]any) (map[string]any, error) {
		out, err := a.dispatch(ctx, protocol.Call{Tool: desktop.UnlockUse, Arguments: args, Policy: ownerPolicy}, nil)
		got, _ := out.(map[string]any)
		return got, err
	}
	const handle = "sec_cccccccccccccccccccccccc"
	prepared, err := call(map[string]any{"action": "prepare", "handle": handle})
	if err != nil || prepared["public_key"] == nil {
		t.Fatalf("prepare at the login window: %v %v", prepared, err)
	}
	args := sealFor(t, handle, prepared, "owner pw")
	args["action"] = "unlock"
	out, err := call(args)
	if err != nil || out["unlocked"] != true || out["was_locked"] != true {
		t.Fatalf("sign in: %v %v", out, err)
	}
	if !slices.Equal(helper.typed, []string{"owner pw"}) || len(screen.typed) != 0 || screen.LockReason() != "" {
		t.Fatalf("typed by the helper %q, on a lock screen %q, reason %q", helper.typed, screen.typed, screen.LockReason())
	}
	if _, err := call(args); err == nil {
		t.Fatal("a sealed password signs in once")
	}
	// Signed in: there is nothing to sign in at, before any key is made.
	if _, err := call(map[string]any{"action": "prepare", "handle": "sec_dddddddddddddddddddddddd"}); err == nil {
		t.Fatal("prepared a sign-in with someone signed in")
	}
	// Another person at the screen: refused before anything is typed.
	screen.mu.Lock()
	screen.reason = desktop.LockOtherUser
	screen.mu.Unlock()
	if _, err := call(map[string]any{"action": "prepare", "handle": "sec_eeeeeeeeeeeeeeeeeeeeeeee"}); err == nil || !strings.HasPrefix(err.Error(), "DESKTOP_LOCKED") {
		t.Fatalf("another person at the screen: %v", err)
	}
	if len(helper.typed) != 1 {
		t.Fatalf("typed %d times", len(helper.typed))
	}
}
