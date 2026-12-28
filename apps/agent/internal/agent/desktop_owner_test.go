package agent

import (
	"context"
	"errors"
	"image"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktop"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktopvideo"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/systempower"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// ownerScreen is a desktop whose screen can be locked, and unlocked by
// typing the right password on its lock screen, as a Mac's can.
type ownerScreen struct {
	mu       sync.Mutex
	locked   bool
	password string
	typed    []string
}

func (s *ownerScreen) Ready() error { return nil }
func (s *ownerScreen) Start() error { return nil }
func (s *ownerScreen) Displays() ([]desktop.Display, error) {
	return []desktop.Display{{Bounds: desktop.Rect{W: 64, H: 48}, Primary: true}}, nil
}
func (s *ownerScreen) Capture(r desktop.Rect) (*image.RGBA, error) {
	return image.NewRGBA(image.Rect(0, 0, r.W, r.H)), nil
}
func (s *ownerScreen) Windows() ([]desktop.Window, error) { return nil, nil }
func (s *ownerScreen) Elements(desktop.Window, int) ([]desktop.Element, bool, error) {
	return nil, false, nil
}
func (s *ownerScreen) WindowAt(int, int) (desktop.Window, error) { return desktop.Window{}, nil }
func (s *ownerScreen) Cursor() (int, int, error)                 { return 0, 0, nil }
func (s *ownerScreen) LastUserInput() time.Time                  { return time.Time{} }
func (s *ownerScreen) Send(steps []desktop.Step, _ func() bool) (int, error) {
	return len(steps), nil
}
func (s *ownerScreen) Focus(desktop.Window) error { return nil }
func (s *ownerScreen) Locked() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.locked
}
func (s *ownerScreen) LockScreen() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.locked = true
	return nil
}
func (s *ownerScreen) SessionLocked() bool { return s.Locked() }
func (s *ownerScreen) UnlockScreen(password string, locked func() bool) error {
	if !locked() {
		return errors.New("the lock screen went away")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.typed = append(s.typed, password)
	if password == s.password {
		s.locked = false
	}
	return nil
}

// ownerDesktopAgent is a terminal-mode Agent on a desktop it can lock and
// unlock, wired as New wires its own.
func ownerDesktopAgent(t *testing.T) (*Agent, *ownerScreen) {
	t.Helper()
	a := secretAgent(t, "managed")
	screen := &ownerScreen{password: "owner pw"}
	a.Desktop = desktop.NewOn(screen)
	a.Desktop.SetUnlockSecrets(a.takeUnlockSecret)
	return a, screen
}

var ownerPolicy = protocol.Policy{DesktopControlEnabled: true, OwnerUnlock: true}

// A computer that can lock and unlock its screen says so in its hello: the
// owner's desktop_unlock tool beside the AI's desktop tools, and Restart and
// Shut down only where they are offered too.
func TestHelloOffersTheOwnersLockAndPowerWhereTheyWork(t *testing.T) {
	a, _ := ownerDesktopAgent(t)
	usePower(t, systempower.Offer{Restart: true})
	hello := a.hello(context.Background())
	tools, capabilities := hello["tools"].([]string), hello["capabilities"].([]string)
	for _, name := range append(append([]string{}, desktop.Tools...), desktop.UnlockUse) {
		if !slices.Contains(tools, name) {
			t.Fatalf("tools %v lack %s", tools, name)
		}
	}
	for _, want := range []string{"desktop_control_v1", "desktop_view_v1", "desktop_input_v1", "desktop_unlock_v1", "desktop_restart_v1"} {
		if !slices.Contains(capabilities, want) {
			t.Fatalf("capabilities %v lack %s", capabilities, want)
		}
	}
	if slices.Contains(capabilities, "desktop_shutdown_v1") {
		t.Fatal("shutting down is not offered here")
	}
	if slices.Contains(capabilities, "desktop_actions_v2") {
		t.Fatal("this screen cannot open apps, so open and quit are not offered")
	}
	if a.desktopUnavailable() != "" || a.DesktopStatus() == nil {
		t.Fatal("desktop control is served")
	}
	// In safe mode nothing of the desktop is offered, and it says why.
	a.Core.Mode = "safe"
	if len(a.desktopTools()) != len(desktop.Tools) || a.desktopCapabilities() != nil || a.desktopUnavailable() != desktop.UnavailableAgentMode {
		t.Fatal("safe mode serves no desktop control")
	}
	if _, err := a.dispatch(context.Background(), protocol.Call{Tool: desktop.UnlockUse, Arguments: map[string]any{"action": "lock"}, Policy: ownerPolicy}); err == nil || !strings.HasPrefix(err.Error(), "DESKTOP_UNSUPPORTED") {
		t.Fatalf("got %v", err)
	}
}

// The owner locks the screen, then unlocks it with a password sealed on
// their device for that one unlock: it is typed on the lock screen once and
// the handle cannot be used again.
func TestOwnerLocksAndUnlocksWithAPasswordSealedForIt(t *testing.T) {
	a, screen := ownerDesktopAgent(t)
	ctx := context.Background()
	call := func(args map[string]any) (map[string]any, error) {
		out, err := a.dispatch(ctx, protocol.Call{Tool: desktop.UnlockUse, Arguments: args, Policy: ownerPolicy})
		got, _ := out.(map[string]any)
		return got, err
	}
	locked, err := call(map[string]any{"action": "lock"})
	if err != nil || locked["locked"] != true || locked["was_locked"] != false || !screen.Locked() {
		t.Fatalf("lock: %v %v", locked, err)
	}
	if again, err := call(map[string]any{"action": "lock"}); err != nil || again["was_locked"] != true {
		t.Fatalf("a locked screen stays locked: %v %v", again, err)
	}
	if _, err := call(map[string]any{"action": "prepare", "handle": "correct horse"}); err == nil || !strings.HasPrefix(err.Error(), "DESKTOP_INVALID_REQUEST") {
		t.Fatalf("a handle must be a one-time secret handle, got %v", err)
	}
	if _, err := call(map[string]any{"action": "type", "handle": "sec_ssssssssssssssssssssssss"}); err == nil || !strings.Contains(err.Error(), "action must be") {
		t.Fatalf("got %v", err)
	}

	const handle = "sec_tttttttttttttttttttttttt"
	prepared, err := call(map[string]any{"action": "prepare", "handle": handle})
	if err != nil || prepared["handle"] != handle {
		t.Fatalf("prepare: %v %v", prepared, err)
	}
	args := sealFor(t, handle, prepared, "owner pw")
	args["action"] = "unlock"
	unlocked, err := call(args)
	if err != nil || unlocked["unlocked"] != true || unlocked["was_locked"] != true || screen.Locked() {
		t.Fatalf("unlock: %v %v", unlocked, err)
	}
	if !slices.Equal(screen.typed, []string{"owner pw"}) {
		t.Fatalf("typed %q", screen.typed)
	}
	if _, err := call(args); err == nil {
		t.Fatal("a sealed password unlocks once")
	}
	// Over an unlocked screen there is nothing to unlock, before any key is made.
	if _, err := call(map[string]any{"action": "prepare", "handle": "sec_uuuuuuuuuuuuuuuuuuuuuuuu"}); err == nil {
		t.Fatal("an unlocked screen is not unlocked")
	}
	if len(screen.typed) != 1 {
		t.Fatalf("nothing more is typed: %q", screen.typed)
	}
	// The owner's route also restarts, where that is offered.
	f := usePower(t, systempower.Offer{Restart: true})
	if out, err := call(map[string]any{"action": "prepare_restart", "handle": "sec_vvvvvvvvvvvvvvvvvvvvvvvv"}); err != nil || out["public_key"] == nil {
		t.Fatalf("prepare_restart: %v %v", out, err)
	}
	if len(f.done) != 0 {
		t.Fatal("preparing restarts nothing")
	}
	// The AI's desktop tools still go to the desktop.
	if _, err := a.dispatch(ctx, protocol.Call{Tool: "desktop_act", Arguments: map[string]any{"action": "dance"}, Policy: protocol.Policy{DesktopControlEnabled: true}}); err == nil {
		t.Fatal("an unknown desktop action is refused")
	}
}

// A power controller that cannot start says so, and the owner's sealed
// password is spent all the same.
func TestOwnerPowerThatDoesNotStartReportsIt(t *testing.T) {
	a := secretAgent(t, "managed")
	saved := powerControl
	powerControl = failingPower{}
	t.Cleanup(func() { powerControl = saved })
	ctx := context.Background()
	const handle = "sec_wwwwwwwwwwwwwwwwwwwwwwww"
	offer := systempower.Offer{Restart: true}
	prepared, err := a.desktopPower(ctx, offer, "prepare_restart", map[string]any{"handle": handle})
	if err != nil {
		t.Fatal(err)
	}
	args := sealFor(t, handle, prepared, "pw")
	if _, err := a.desktopPower(ctx, offer, "restart", args); err == nil || !strings.HasPrefix(err.Error(), systempower.ErrPassword) {
		t.Fatalf("got %v", err)
	}
	if _, err := a.desktopPower(ctx, offer, "restart", args); err == nil || strings.HasPrefix(err.Error(), systempower.ErrPassword) {
		t.Fatalf("the password was used once, got %v", err)
	}
}

type failingPower struct{}

func (failingPower) Offer() systempower.Offer { return systempower.Offer{Restart: true} }
func (failingPower) Restart(context.Context, string) error {
	return errors.New(systempower.ErrPassword + ": macOS did not accept the password.")
}
func (failingPower) ShutDown(context.Context, string) error { return errors.New("not offered") }

// Live Desktop's messages from the Relay reach the desktop while it may run,
// and what the desktop says goes back to the Relay; when it may not run,
// any message stops it instead.
func TestLiveDesktopMessagesReachTheDesktop(t *testing.T) {
	a, _ := ownerDesktopAgent(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sent := make(chan any, 16)
	a.forwardDesktop(ctx, func(message any) error { sent <- message; return nil }, cancel)
	next := func(want string) map[string]any {
		t.Helper()
		for {
			select {
			case message := <-sent:
				if m, ok := message.(map[string]any); ok && m["type"] == want {
					return m
				}
			case <-time.After(3 * time.Second):
				t.Fatalf("no %s message", want)
			}
		}
	}

	if a.desktopMessage("hello", nil) {
		t.Fatal("other messages are not Live Desktop's")
	}
	if !a.desktopMessage("desktop_ai", []byte("not json")) {
		t.Fatal("a malformed Live Desktop message is still Live Desktop's")
	}
	a.desktopMessage("desktop_ai", []byte(`{"action":"state"}`))
	if state := next(desktop.ControlStateType); state["ai_paused"] != false || state["reason"] != "current" {
		t.Fatalf("got %v", state)
	}
	a.desktopMessage("desktop_ai", []byte(`{"action":"pause"}`))
	if state := next(desktop.ControlStateType); state["ai_paused"] != true {
		t.Fatalf("got %v", state)
	}
	a.desktopMessage("desktop_ai", []byte(`{"action":"resume"}`))
	if state := next(desktop.ControlStateType); state["ai_paused"] != false {
		t.Fatalf("got %v", state)
	}
	a.SetAIPaused(true)
	if !a.Desktop.AIPaused() || a.DesktopStatus()["ai_paused"] != true {
		t.Fatal("the computer's own menu pauses the AI")
	}
	next(desktop.ControlStateType)
	a.SetAIPaused(false)
	if state := next(desktop.ControlStateType); state["ai_paused"] != false || a.Desktop.AIPaused() {
		t.Fatalf("and resumes it: %v", state)
	}

	// A viewer's input that cannot be used is refused back to it.
	a.desktopMessage("desktop_input", []byte(`{"session":"viewer-1","seq":1,"event":{"type":"fly"}}`))
	if refused := next(desktop.InputRefusedType); refused["session"] != "viewer-1" {
		t.Fatalf("got %v", refused)
	}

	// The owner's view: watching sends the picture, options choose the
	// display, and anything else ends it.
	a.desktopMessage("desktop_view", []byte(`{"action":"watch"}`))
	next(desktop.LiveFrameType)
	a.desktopMessage("desktop_view", []byte(`{"action":"options","display":0,"quality":"high"}`))
	a.desktopMessage("desktop_view", []byte(`{"action":"watch","patches":true,"key":true,"video_only":false}`))
	a.desktopMessage(desktopvideo.SignalType, []byte(`{"action":"answer","stream_id":"none","sdp":"v=0"}`))
	a.desktopMessage(desktopvideo.SignalType, []byte(`{"action":"stop","stream_id":"none"}`))
	a.desktopMessage("desktop_view", []byte(`{"action":"leave"}`))
	a.logVideo(desktopvideo.Signal{Action: "offer"})
	a.logVideo(desktopvideo.Signal{Action: "ready"})
	a.logVideo(desktopvideo.Signal{Action: "ended", Reason: "test"})

	// Paused by its owner, Live Desktop may not run: a watch stops it.
	cfg := a.cfg()
	cfg.ExecutionPaused = true
	a.mu.Lock()
	a.Config = cfg
	a.mu.Unlock()
	if a.desktopServes() {
		t.Fatal("a paused Agent serves no Live Desktop")
	}
	if !a.desktopMessage("desktop_view", []byte(`{"action":"watch"}`)) {
		t.Fatal("still Live Desktop's message")
	}
	a.stopDesktop()
}

// A computer without a screen, such as a server, writes a coding agent's key to a
// file that only its user can read like any other.
func TestHelloOffersPrivateFilesWithoutADesktop(t *testing.T) {
	a, _ := ownerDesktopAgent(t)
	a.Desktop = nil
	hello := a.hello(context.Background())
	capabilities := hello["capabilities"].([]string)
	if slices.Contains(capabilities, "desktop_control_v1") || !slices.Contains(capabilities, "private_file_v1") {
		t.Fatalf("capabilities %v", capabilities)
	}
}
