package agent

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/codingagent"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/execution"
)

// The Relay starts a coding agent again as soon as this computer is back. What
// was left of the one before must be gone by then, also on a paused computer
// (lifeline.EndLeft, and its test for the processes themselves).
func TestWhatTheLastAgentLeftIsSeenToBeforeItConnects(t *testing.T) {
	for name, start := range map[string]func(config.Config) *Agent{
		"at work": func(cfg config.Config) *Agent { return New(cfg, "test", false, nil) },
		"paused":  func(cfg config.Config) *Agent { return NewWake(cfg, "test", nil) },
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("REMOTEARC_HOME", t.TempDir())
			left := filepath.Join(config.Dir(), "agent-sessions", "as_0123456789abcdef.json")
			if err := os.MkdirAll(filepath.Dir(left), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(left, []byte(`{"pid":2147483000,"started":"long ago"}`), 0o600); err != nil {
				t.Fatal(err)
			}
			there := make(chan bool, 10)
			relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/agent" {
					_, err := os.Stat(left)
					there <- err == nil
				}
				w.WriteHeader(http.StatusServiceUnavailable)
			}))
			defer relay.Close()
			cfg := config.Config{DeviceID: "test", DeviceToken: "test-token", Origin: relay.URL, Mode: "safe"}
			if err := config.Save(cfg); err != nil {
				t.Fatal(err)
			}
			a := start(cfg)
			a.Background = fakeBackground{}
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan error, 1)
			go func() { done <- a.Run(ctx) }()
			defer func() { cancel(); <-done }()
			select {
			case still := <-there:
				if still {
					t.Fatal("it connected before it saw to that")
				}
			case <-time.After(20 * time.Second):
				t.Fatal("it did not connect")
			}
		})
	}
}

// Antigravity's turns, and those of an older Codex, are commands. They end with the
// Agent as an open session does; what else runs in the background does not.
func TestATurnThatIsACommandIsHeld(t *testing.T) {
	t.Setenv("REMOTEARC_HOME", t.TempDir())
	a := New(config.Config{DeviceID: "test", Mode: "managed"}, "test", false, nil)
	defer a.Core.Close()
	held := func() (names []string) {
		entries, _ := os.ReadDir(filepath.Join(config.Dir(), "agent-sessions"))
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		return names
	}
	command := "sleep 60"
	if runtime.GOOS == "windows" {
		command = "ping -n 60 127.0.0.1"
	}
	start := func(announce *execution.Announce) string {
		t.Helper()
		out, err := a.Core.Processes.BackgroundWithin(t.Context(), command, "", 0, "", 0, announce)
		if err != nil {
			t.Fatal(err)
		}
		return out["process_id"].(string)
	}
	start(nil)
	start(&execution.Announce{Tag: "aw_0123456789ab", Turn: 1}) // one that an agent waits for
	if names := held(); len(names) != 0 {
		t.Fatalf("held: %q", names)
	}
	turn := start(&execution.Announce{Tag: "ar_0123456789ab", Turn: 3})
	if names := held(); !slices.Equal(names, []string{"ar_0123456789ab-3.json"}) {
		t.Fatalf("held: %q", names)
	}
	// Stop says so when the command has not ended within its 5 seconds, as on a slow
	// Windows machine: it is asked again until it has. The limit only catches a hang.
	limit := time.Now().Add(time.Minute)
	for {
		_, err := a.Core.Processes.Stop(turn)
		if err == nil {
			break
		}
		if !strings.Contains(err.Error(), "did not stop within the shutdown deadline") || time.Now().After(limit) {
			t.Fatal(err)
		}
	}
	for ; len(held()) != 0; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(limit) {
			t.Fatalf("held after its end: %q", held())
		}
	}
}

// The Relay hears of a turn that is a command and was cut off, unless this Agent
// ends as well: then it has the conversation go on.
func TestATurnThatIsACommandAndEndsWithThisAgent(t *testing.T) {
	code := func(n int) *int { return &n }
	for name, c := range map[string]struct {
		exit  *int
		tag   string
		ends  bool
		heard bool
	}{
		"it fails":                      {code(1), "ar_0123456789ab", false, true},
		"it fails with this Agent":      {code(143), "ar_0123456789ab", true, false},
		"it is killed with this Agent":  {nil, "ar_0123456789ab", true, false},
		"it is done as this Agent ends": {code(0), "ar_0123456789ab", true, true},
		"it is a command of no agent's": {code(1), "aw_0123456789ab", true, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			a := New(config.Config{DeviceID: "test", Mode: "managed"}, "test", false, nil)
			defer a.Core.Close()
			a.processEnds.open(1)
			a.Core.Processes.OnEnd(execution.Ended{Announce: execution.Announce{Tag: c.tag, Turn: 1}, ExitCode: c.exit})
			if c.ends {
				time.Sleep(codingagent.EndsWithin / 4)
				close(a.ending)
			}
			time.Sleep(codingagent.EndsWithin * 3 / 2)
			if heard := len(a.processEnds.due(1)) == 1; heard != c.heard {
				t.Errorf("the Relay hears of it: %v", heard)
			}
		})
	}
}
