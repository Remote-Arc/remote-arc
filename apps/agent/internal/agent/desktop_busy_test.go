package agent

import (
	"context"
	"reflect"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktop"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// busyScreen takes no input from the first pointer move on, until release: a
// computer whose program in front does not answer, or that types a long text.
type busyScreen struct {
	*ownerScreen
	mu         sync.Mutex
	sent       []desktop.Step
	held, free chan struct{}
	once       sync.Once
	// keyUp is how long it takes to let go of a key.
	keyUp time.Duration
}

func (s *busyScreen) Send(steps []desktop.Step, abort func() bool) (int, error) {
	for i, step := range steps {
		switch step.Kind {
		case desktop.StepMove:
			s.once.Do(func() { close(s.held); <-s.free })
		case desktop.StepKeyUp:
			time.Sleep(s.keyUp)
		}
		if abort() {
			return i, nil
		}
		s.mu.Lock()
		s.sent = append(s.sent, step)
		s.mu.Unlock()
	}
	return len(steps), nil
}

// keys are the keys that went down (+) and up (-), in order.
func (s *busyScreen) keys() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []string{}
	for _, step := range s.sent {
		switch step.Kind {
		case desktop.StepKeyDown:
			out = append(out, "+"+step.Key)
		case desktop.StepKeyUp:
			out = append(out, "-"+step.Key)
		}
	}
	return out
}

func busyAgent(t *testing.T) (a *Agent, screen *busyScreen, release func()) {
	t.Helper()
	screen = &busyScreen{ownerScreen: &ownerScreen{}, held: make(chan struct{}), free: make(chan struct{})}
	a = secretAgent(t, "managed")
	a.Desktop = desktop.NewOn(struct{ desktop.Platform }{screen})
	release = sync.OnceFunc(func() { close(screen.free) })
	return a, screen, release
}

func viewerKey(seq int, down bool) map[string]any {
	return map[string]any{"type": "desktop_input", "session": "viewer", "seq": seq, "event": map[string]any{"kind": "key", "key": "shift", "down": down}}
}

func viewerMove(seq int) map[string]any {
	return map[string]any{"type": "desktop_input", "session": "viewer", "seq": seq, "event": map[string]any{"kind": "move", "x": 0.5, "y": 0.5}}
}

// A new viewer, a pause and more input than the computer takes all go through
// the loop that every call comes in by.
func TestCallsAreAnsweredWhileTheScreenIsBusy(t *testing.T) {
	a, screen, release := busyAgent(t)
	relay := &callingRelay{}
	relay.serve(t, a)
	defer release()
	relay.send(t, viewerMove(1))
	<-screen.held
	for _, action := range []string{"state", "pause", "resume"} {
		relay.send(t, map[string]any{"type": "desktop_ai", "action": action})
	}
	for i := range 100 {
		relay.send(t, viewerKey(i+2, i%2 == 0))
	}
	relay.send(t, map[string]any{"type": "desktop_input", "session": "viewer", "end": true})
	relay.call(t, "next", "get_file_info", 45*time.Second)
	if got := relay.answer(t, "next", 10*time.Second); got != "" {
		t.Fatalf("a call while the screen is busy: %q", got)
	}
}

func TestTheConnectionComesBackWhileTheScreenIsBusy(t *testing.T) {
	a, screen, release := busyAgent(t)
	relay := &callingRelay{}
	relay.serve(t, a)
	defer release()
	relay.send(t, viewerKey(1, true))
	relay.send(t, viewerMove(2))
	<-screen.held
	relay.mu.Lock()
	relay.conn.Close()
	relay.mu.Unlock()
	relay.connected(t, 2)
	// The viewer is back too, and holds the same key.
	relay.send(t, viewerKey(1, true))
	relay.call(t, "next", "get_file_info", 45*time.Second)
	if got := relay.answer(t, "next", 10*time.Second); got != "" {
		t.Fatalf("a call on the new connection: %q", got)
	}
	release()
	want := []string{"+shift", "-shift", "+shift"}
	if !relay.wait(10*time.Second, func() bool { return len(screen.keys()) >= len(want) }) || !reflect.DeepEqual(screen.keys(), want) {
		t.Fatalf("keys %v, want %v", screen.keys(), want)
	}
}

// The AI's next call comes right behind the pause, while its last action still
// hangs.
func TestAPauseFromLiveDesktopCountsForTheVeryNextCall(t *testing.T) {
	a, screen, release := busyAgent(t)
	relay := &callingRelay{}
	relay.serve(t, a)
	defer release()
	desktopCall := func(id, tool string, args map[string]any) {
		relay.send(t, map[string]any{"type": "call", "id": id, "tool": tool, "arguments": args,
			"policy":     map[string]any{"desktopControlEnabled": true},
			"expires_at": time.Now().Add(45 * time.Second).UTC().Format(time.RFC3339Nano)})
	}
	desktopCall("look", "desktop_snapshot", map[string]any{"include_image": false})
	if got := relay.answer(t, "look", 10*time.Second); got != "" {
		t.Fatalf("a look before the pause: %q", got)
	}
	desktopCall("act", "desktop_act", map[string]any{"snapshot_id": "d1", "action": "move", "x": 5, "y": 5})
	<-screen.held
	relay.send(t, map[string]any{"type": "desktop_ai", "action": "pause"})
	desktopCall("next", "desktop_snapshot", map[string]any{"include_image": false})
	if got := relay.answer(t, "next", 10*time.Second); !strings.HasPrefix(got, desktop.ErrAIPaused) {
		t.Fatalf("a call right after the pause: %q", got)
	}
	release()
	if got := relay.answer(t, "act", 10*time.Second); !strings.HasPrefix(got, desktop.ErrAIPaused) {
		t.Fatalf("the action the pause stopped: %q", got)
	}
}

// Nobody lets go of a key once the process is gone.
func TestTheAgentLetsGoOfHeldKeysBeforeItEnds(t *testing.T) {
	a, screen, release := busyAgent(t)
	release()
	screen.keyUp = 300 * time.Millisecond
	t.Cleanup(func() { // after serve's, which ends the Agent
		if got := screen.keys(); !reflect.DeepEqual(got, []string{"+shift", "-shift"}) {
			t.Errorf("the Agent ended with the keys %v", got)
		}
	})
	relay := &callingRelay{}
	relay.serve(t, a)
	relay.send(t, viewerKey(1, true))
	if !relay.wait(10*time.Second, func() bool { return len(screen.keys()) == 1 }) {
		t.Fatal("the key never went down")
	}
}

func TestABusyScreenDoesNotKeepTheAgentFromEnding(t *testing.T) {
	wait := desktopReleaseWait
	desktopReleaseWait = 50 * time.Millisecond
	t.Cleanup(func() { desktopReleaseWait = wait })
	a, screen, release := busyAgent(t)
	t.Cleanup(release) // after serve's, which fails when the Agent does not end
	relay := &callingRelay{}
	relay.serve(t, a)
	relay.send(t, viewerMove(1))
	<-screen.held
}

// The supervisor ends the process after 10 seconds, so what a screen costs may
// not be taken from the browsers, sessions and commands that end too.
func TestTheRestOfTheAgentEndsBeforeItWaitsForTheScreen(t *testing.T) {
	wait := desktopReleaseWait
	desktopReleaseWait = time.Hour
	t.Cleanup(func() { desktopReleaseWait = wait })
	a, screen, release := busyAgent(t)
	defer release()
	a.Config.Origin = "http://127.0.0.1:1" // nothing listens there
	if err := config.Save(a.Config); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ended := make(chan error, 1)
	go func() { ended <- a.Run(ctx) }()
	a.Desktop.QueueInput("viewer", 1, map[string]any{"kind": "move", "x": 0.5, "y": 0.5}, false)
	<-screen.held
	command := "sleep 60"
	if runtime.GOOS == "windows" {
		command = "ping -n 60 127.0.0.1 >nul"
	}
	if _, err := a.Core.Call(ctx, "start_process", map[string]any{"command": command, "background": true}, protocol.Policy{}); err != nil {
		t.Fatal(err)
	}
	if n := a.backgroundRunning(); n != 1 {
		t.Fatalf("%d commands run", n)
	}
	cancel()
	for end := time.Now().Add(10 * time.Second); a.backgroundRunning() > 0; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the command still runs while the Agent waits for the screen")
		}
	}
	select {
	case <-ended:
		t.Fatal("the Agent ended without waiting for the screen")
	default:
	}
	release()
	<-ended
}
