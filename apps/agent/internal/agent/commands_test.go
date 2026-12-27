package agent

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/journal"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/stopreason"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/execution"
)

// shortHome is a home folder whose path leaves room for a socket. The usual place for
// temporary files does not on macOS: with a number of ten digits the path of a socket
// there has 104 characters, one too many.
func shortHome(t *testing.T) {
	t.Helper()
	in := "/tmp"
	if runtime.GOOS == "windows" {
		in = ""
	}
	home, err := os.MkdirTemp(in, "ra")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("REMOTEARC_HOME", home)
	t.Setenv("INVOCATION_ID", "")
	t.Cleanup(func() {
		if t.Failed() {
			b, _ := os.ReadFile(filepath.Join(home, "events.log"))
			t.Logf("events.log:\n%s", b)
		}
		execution.StopLeftCommands(CommandsDir())
		os.RemoveAll(home)
	})
}

// serviceAgent is an Agent of the background service with one command that runs, or
// that the Agent before it left.
func serviceAgent(t *testing.T, start bool) (a *Agent, end context.CancelCauseFunc, ended func()) {
	t.Helper()
	a = New(config.Config{DeviceID: "device"}, "99.0.0", true, &journal.Journal{Dir: config.Home()})
	ctx, cancel := context.WithCancelCause(context.Background())
	ended = a.startCommands(ctx)
	if start {
		command := "sleep 60"
		if runtime.GOOS == "windows" {
			command = "ping -n 60 127.0.0.1"
		}
		if _, err := a.Core.Processes.Background(command, "", 0); err != nil {
			t.Fatal(err)
		}
	}
	return a, cancel, ended
}

// Whoever adds another way to end an Agent gets a stop without a thought for it.
func TestCommandsGoOnOnlyForAnotherRelease(t *testing.T) {
	for _, c := range []struct {
		why  error
		stay int
	}{
		{stopreason.Replaced, 1},
		{stopreason.RemoteRequest, 0}, // a pause, a stop or a removed computer
		{stopreason.LocalRequest, 0},
		{stopreason.WentBack, 0},
		{stopreason.LeaseLost, 0},
		{stopreason.Signal(os.Interrupt), 0},
		{nil, 0},
	} {
		shortHome(t)
		_, end, ended := serviceAgent(t, true)
		if c.why != nil {
			end(c.why)
		}
		ended()
		next, _, endNext := serviceAgent(t, false)
		if n := next.Core.Processes.BackgroundCount(); n != c.stay {
			t.Errorf("%v: %d go on, not %d", c.why, n, c.stay)
		}
		endNext()
	}
}

func TestAPausedComputerStopsWhatWasLeft(t *testing.T) {
	shortHome(t)
	_, end, ended := serviceAgent(t, true)
	end(stopreason.Replaced)
	ended()
	NewWake(config.Config{DeviceID: "device"}, "99.0.1", nil).startCommands(context.Background())()
	if n := execution.StopLeftCommands(CommandsDir()); n != 0 {
		t.Fatalf("%d still ran", n)
	}
}

func TestAnUpdateDoesNotWaitForCommandsThatStay(t *testing.T) {
	shortHome(t)
	a, _, ended := serviceAgent(t, true)
	defer ended()
	work := a.Status()["activeWork"].(map[string]any)
	if work["managedProcesses"] != 1 || work["processes_that_stay"] != 1 || busySummary(a.Status()) != "" {
		t.Fatalf("%v, busy with %q", work, busySummary(a.Status()))
	}
	// One in a terminal ends its commands with it, so an update waits.
	terminal := New(config.Config{DeviceID: "another"}, "99.0.0", false, nil)
	defer terminal.startCommands(context.Background())()
	if _, err := terminal.Core.Processes.Background("sleep 60 || ping -n 60 127.0.0.1", "", 0); err != nil {
		t.Fatal(err)
	}
	if got := busySummary(terminal.Status()); got != "1 managed process(es)" {
		t.Fatalf("busy with %q", got)
	}
}

// Without a watcher an update waits for the command. The log says why, once.
func TestTheLogSaysWhyACommandHasNoWatcher(t *testing.T) {
	shortHome(t)
	t.Setenv("REMOTEARC_HOME", filepath.Join(config.Home(), strings.Repeat("long", 20)))
	a, _, ended := serviceAgent(t, true)
	defer ended()
	if _, err := a.Core.Processes.Background("sleep 60 || ping -n 60 127.0.0.1", "", 0); err != nil {
		t.Fatal(err)
	}
	a.Journal.Settle()
	log, err := os.ReadFile(filepath.Join(config.Home(), "events.log"))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(log), "An update waits for background commands here. They have no watcher: the path of its socket has"); n != 1 || strings.Contains(string(log), "sleep") {
		t.Fatalf("%d times:\n%s", n, log)
	}
}
