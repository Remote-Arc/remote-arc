package agent

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/browserrunner"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/codingagent"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktop"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/systempower"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// usedScreen is a computer's screen that remembers what reached its mouse and keyboard,
// and whether anyone looked at it.
type usedScreen struct {
	ownerScreen
	steps []desktop.Step
	seen  int
}

func (s *usedScreen) Capture(r desktop.Rect) (*image.RGBA, error) {
	s.mu.Lock()
	s.seen++
	s.mu.Unlock()
	return s.ownerScreen.Capture(r)
}
func (s *usedScreen) Send(steps []desktop.Step, _ func() bool) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.steps = append(s.steps, steps...)
	return len(steps), nil
}
func (s *usedScreen) used() (looked, acted int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.seen, len(s.steps)
}

// pausedAgent is a paused computer's Agent, on a screen of its own.
func pausedAgent(t *testing.T, mode string) (*Agent, *usedScreen) {
	t.Helper()
	t.Setenv("REMOTEARC_HOME", t.TempDir())
	cfg := config.Config{DeviceID: "fixture", DeviceToken: "secret", Origin: "http://127.0.0.1:1", Mode: mode, ExecutionPaused: true}
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	a := NewWake(cfg, "test", nil)
	screen := &usedScreen{ownerScreen: ownerScreen{password: "owner pw"}}
	a.Desktop = desktop.NewOn(screen)
	t.Cleanup(a.stopDesktop)
	return a, screen
}

// everything is a policy with every switch on that a computer's owner has, and none of
// what only the owner's own requests carry.
func everything(owner bool) protocol.Policy {
	var policy protocol.Policy
	fields := reflect.ValueOf(&policy).Elem()
	for i := range fields.NumField() {
		if fields.Field(i).Kind() == reflect.Bool {
			fields.Field(i).SetBool(true)
		}
	}
	policy.OwnerUnlock = owner
	return policy
}

// Every tool that a running Agent has, for AI or for the Dashboard, is refused by a
// paused one, whatever the call says about itself: all but resuming, the background
// connection, and the owner's own lock and unlock.
func TestAPausedAgentRefusesEveryToolOfARunningOne(t *testing.T) {
	running, _ := ownerDesktopAgent(t)
	usePower(t, systempower.Offer{Restart: true, ShutDown: true, SetUp: true})
	tools := running.hello(context.Background())["tools"].([]string)
	if len(tools) < 25 || !slices.Contains(tools, "start_process") || !slices.Contains(tools, "desktop_act") {
		t.Fatalf("a running Agent lists %v", tools)
	}
	tools = slices.Concat(tools, desktop.Tools, browserrunner.Tools, codingagent.Tools, secretTools,
		[]string{"browser_runner_wait", UpdateTool, AgentSessionsTool, "a tool of a later version"})

	a, screen := pausedAgent(t, "managed")
	for _, tool := range tools {
		switch tool {
		case "set_device_runtime", "set_background_agent", "background_agent_status", startupSettingsTool:
			continue
		}
		for _, owner := range []bool{false, true} {
			if owner && tool == desktop.UnlockUse {
				continue // below, action by action
			}
			_, err := a.dispatch(context.Background(), protocol.Call{Tool: tool, Policy: everything(owner),
				Arguments: map[string]any{"action": "lock", "path": "/", "command": "true", "handle": "sec_aaaaaaaaaaaaaaaaaaaaaaaa"}})
			if err == nil || !strings.Contains(err.Error(), "paused") {
				t.Errorf("%s, marked as the owner's: %v: a paused Agent answered %v", tool, owner, err)
			}
		}
	}
	for _, action := range []string{"prepare_restart", "restart", "prepare_shutdown", "shutdown", "prepare_restart_setup", "restart_setup", "resume", "", "Unlock"} {
		_, err := a.dispatch(context.Background(), protocol.Call{Tool: desktop.UnlockUse, Policy: ownerPolicy, Arguments: map[string]any{"action": action}})
		if err == nil || !strings.Contains(err.Error(), "paused") {
			t.Errorf("%q waits until the computer is resumed: %v", action, err)
		}
	}
	if looked, acted := screen.used(); looked != 0 || acted != 0 || screen.Locked() {
		t.Fatalf("the screen was looked at %d times, given %d steps, locked %v", looked, acted, screen.Locked())
	}

	hello := a.hello(context.Background())
	want := []string{"background_agent_status", "set_background_agent", "desktop_unlock", "set_device_runtime"}
	if a.startupSwitch() != nil { // a Mac or Windows, whose settings have one
		want = append(want, startupSettingsTool)
	}
	if got := hello["tools"].([]string); !slices.Equal(got, want) {
		t.Errorf("a paused Agent lists %v, not %v", got, want)
	}
	for _, capability := range hello["capabilities"].([]string) {
		if strings.HasPrefix(capability, "desktop_") && !slices.Contains([]string{
			"desktop_view_v1", "desktop_input_v1", "desktop_video_v1", "desktop_stream_limits_v1",
			"desktop_unlock_v1", "desktop_own_session_v1", liveWhilePaused}, capability) {
			t.Errorf("a paused Agent offers %s", capability)
		}
	}
}

// The owner's route is the Relay's mark on the call. What an AI can write, the
// arguments, does not make one.
func TestAnAICannotBorrowTheOwnersRouteToAPausedComputer(t *testing.T) {
	a, screen := pausedAgent(t, "managed")
	for _, action := range []string{"prepare", "unlock", "lock"} {
		var call protocol.Call
		if err := json.Unmarshal([]byte(`{"type":"call","id":"1","tool":"desktop_unlock",
			"arguments":{"action":"`+action+`","handle":"sec_aaaaaaaaaaaaaaaaaaaaaaaa","ownerUnlock":true,"owner_unlock":true,"policy":{"ownerUnlock":true}},
			"policy":{"desktopControlEnabled":true}}`), &call); err != nil {
			t.Fatal(err)
		}
		if _, err := a.dispatch(context.Background(), call); err == nil || !strings.Contains(err.Error(), "paused") {
			t.Errorf("%s without the Relay's mark: %v", action, err)
		}
	}
	if screen.Locked() {
		t.Fatal("the screen was locked")
	}
}

// What the owner has of a paused computer: its picture, their mouse and keyboard, and
// getting past its lock screen with a password sealed for that one unlock.
func TestTheOwnerWatchesUsesAndUnlocksAPausedComputer(t *testing.T) {
	a, screen := pausedAgent(t, "managed")
	if capabilities := a.hello(context.Background())["capabilities"].([]string); !slices.Contains(capabilities, liveWhilePaused) || !slices.Contains(capabilities, "desktop_view_v1") {
		t.Fatalf("a paused Agent offers %v", capabilities)
	}
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	sent := make(chan string, 64)
	a.forwardDesktop(ctx, func(message any) error {
		if body, _ := message.(map[string]any); body != nil {
			select {
			case sent <- body["type"].(string):
			default:
			}
		}
		return nil
	}, stop)
	if !a.desktopMessage("desktop_view", []byte(`{"type":"desktop_view","action":"watch","patches":false,"key":true}`)) {
		t.Fatal("not taken as a Live Desktop message")
	}
	for deadline := time.After(10 * time.Second); ; {
		select {
		case kind := <-sent:
			if kind != "desktop_frame" {
				continue
			}
		case <-deadline:
			t.Fatal("no picture of a paused computer")
		}
		break
	}
	a.desktopMessage("desktop_input", []byte(`{"type":"desktop_input","session":"s","seq":1,"event":{"kind":"key","key":"a","down":true}}`))
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, acted := screen.used(); acted > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the owner's key did not reach a paused computer")
		}
	}

	owner := func(args map[string]any) (map[string]any, error) {
		out, err := a.dispatch(ctx, protocol.Call{Tool: desktop.UnlockUse, Arguments: args, Policy: ownerPolicy})
		got, _ := out.(map[string]any)
		return got, err
	}
	if out, err := owner(map[string]any{"action": "lock"}); err != nil || out["locked"] != true || !screen.Locked() {
		t.Fatalf("lock: %v %v", out, err)
	}
	const handle = "sec_cccccccccccccccccccccccc"
	prepared, err := owner(map[string]any{"action": "prepare", "handle": handle})
	if err != nil {
		t.Fatal(err)
	}
	args := sealFor(t, handle, prepared, "owner pw")
	args["action"] = "unlock"
	if out, err := owner(args); err != nil || out["unlocked"] != true || screen.Locked() {
		t.Fatalf("unlock: %v %v", out, err)
	}
	if _, err := owner(args); err == nil {
		t.Fatal("a sealed password unlocks once")
	}
}

// An Agent that only lets AI read (--safe) has no Live Desktop, paused or not. One that
// was paused a moment ago, and is about to give way to the paused one, starts nothing.
func TestLiveDesktopOfAPausedComputerFollowsItsMode(t *testing.T) {
	safe, _ := pausedAgent(t, "safe")
	hello := safe.hello(context.Background())
	for _, name := range slices.Concat(hello["tools"].([]string), hello["capabilities"].([]string)) {
		if strings.HasPrefix(name, "desktop_") {
			t.Errorf("an Agent in safe mode offers %s", name)
		}
	}
	if _, err := safe.dispatch(context.Background(), protocol.Call{Tool: desktop.UnlockUse, Arguments: map[string]any{"action": "lock"}, Policy: ownerPolicy}); err == nil {
		t.Error("an Agent in safe mode locked the screen")
	}

	// Whatever mode is saved for this computer, pausing it neither gives nor takes Live
	// Desktop. --developer is saved as managed today; an old file may still say developer.
	for _, mode := range []string{"safe", "developer", "managed", "full", ""} {
		paused, _ := pausedAgent(t, mode)
		running := New(paused.cfg(), "test", false, nil)
		running.Desktop = paused.Desktop
		if running.liveReady() != paused.liveReady() || paused.liveReady() != (mode != "safe") {
			t.Errorf("mode %q: Live Desktop while running %v, while paused %v", mode, running.liveReady(), paused.liveReady())
		}
	}

	going, screen := ownerDesktopAgent(t)
	cfg := going.cfg()
	cfg.ExecutionPaused = true
	going.Config = cfg
	if going.desktopServes() {
		t.Error("an Agent whose owner has just paused it goes on serving the view")
	}
	if _, err := going.dispatch(context.Background(), protocol.Call{Tool: desktop.UnlockUse, Arguments: map[string]any{"action": "lock"}, Policy: ownerPolicy}); err == nil || screen.Locked() {
		t.Errorf("locked by an Agent that is giving way: %v", err)
	}
}

// Pausing the computer and pausing the AI on its screen are two things. A paused Agent
// neither reads nor writes the second, so the Agent after it finds what its owner left,
// also where the disk will not take a change.
func TestAPausedAgentLeavesTheAIsPauseAsItIs(t *testing.T) {
	for _, before := range []bool{false, true} {
		a, _ := pausedAgent(t, "managed")
		mark := config.AIPausePath()
		if err := os.MkdirAll(filepath.Dir(mark), 0o700); err != nil {
			t.Fatal(err)
		}
		if before {
			if err := os.WriteFile(mark, []byte("Paused by the owner\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		end := a.startDesktop()
		for _, action := range []string{"pause", "resume", "pause"} {
			a.desktopMessage("desktop_ai", []byte(`{"type":"desktop_ai","action":"`+action+`"}`))
		}
		a.SetAIPaused(!before)
		if a.Desktop.AIPaused() || a.DesktopStatus() != nil {
			t.Error("a paused Agent has no AI to pause, and says nothing of one")
		}
		end()
		if _, err := os.Lstat(mark); before != (err == nil) {
			t.Errorf("paused before: %v, and after: %v", before, err)
		}
	}
}

// A pause of the computer that the disk does not take is no pause: the Agent says so and
// goes on as it was, for AI and for its owner.
func TestAComputerWhosePauseIsNotSavedGoesOnAsItWas(t *testing.T) {
	a, _ := ownerDesktopAgent(t)
	yes := true
	cfg := a.cfg()
	cfg.BackgroundEnabled = &yes
	if err := config.Save(cfg); err != nil {
		t.Fatal(err)
	}
	a.Config = cfg
	a.Background, a.Stop = activeBackground{}, func() { t.Error("it gave way without a saved pause") }
	a.Save = func(config.Config) error { return errors.New("the disk is full") }
	if _, err := a.dispatch(context.Background(), protocol.Call{Tool: "set_device_runtime", Arguments: map[string]any{"paused": true}}); err == nil || !strings.Contains(err.Error(), "disk is full") {
		t.Fatalf("pausing without a disk: %v", err)
	}
	if !a.desktopServes() || !hasTool(a, "desktop_act") {
		t.Fatal("neither AI nor the owner lost anything")
	}
	time.Sleep(900 * time.Millisecond) // it would give way within 750 ms
}
