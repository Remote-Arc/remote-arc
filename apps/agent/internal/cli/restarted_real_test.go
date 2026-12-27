package cli

import (
	"context"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/codingagent"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/control"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/lifeline"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/service"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
)

// The coding agents that end with an Agent did not fail: the Relay is told nothing of
// their end, finds their sessions gone when an Agent is back, and has their
// conversations go on. The real programs and this computer's own background service,
// as in go_back_real_test.go: REMOTEARC_TEST_RESTART is system or stand-in.
func TestARestartedAgentDoesNotSayThatItsCodingAgentsFailed(t *testing.T) {
	onThisComputer(t, "REMOTEARC_TEST_RESTART")
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	t.Setenv("CODEX_HOME", t.TempDir())
	folder, work := withFakeAIs(t), t.TempDir()
	if os.Getenv("REMOTEARC_TEST_RESTART") == "system" {
		inheritedByServices(t, "PATH", aiFolder, "CLAUDE_CONFIG_DIR", "CODEX_HOME")
	}
	program, next := buildAgent(t, "0.98.0"), buildAgent(t, badRelease)

	remote := &callingService{answers: map[string]map[string]any{}}
	server := httptest.NewServer(remote)
	defer server.Close()
	dir, on := filepath.Join(config.Dir(), "agent"), true
	if err := config.Save(config.Config{DeviceID: "computer", DeviceToken: "private-token", DeviceName: "Desk",
		Origin: server.URL, Mode: "managed", BackgroundEnabled: &on}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if t.Failed() {
			for _, name := range []string{"agent.log", "agent-error.log"} {
				b, _ := os.ReadFile(filepath.Join(config.Dir(), "logs", name))
				t.Logf("%s:\n%s", name, b[max(0, len(b)-4000):])
			}
		}
		_ = exec.Command(next, "--stop").Run()
	})
	ends := func() []map[string]any {
		remote.mu.Lock()
		defer remote.mu.Unlock()
		return append([]map[string]any{}, remote.ends...)
	}
	kill := func(pid int) {
		if process, err := os.FindProcess(pid); err == nil {
			_ = process.Kill()
		}
	}
	stop := func() {
		if _, err := control.Request(context.Background(), dir, "POST", "/stop"); err != nil {
			t.Fatal(err)
		}
	}
	worker := func() int {
		status, _ := control.Request(context.Background(), dir, "GET", "/status")
		pid, _ := status["pid"].(float64)
		return int(pid)
	}
	runAgent(t, program, "--background", "--update-handoff")
	eventually(t, time.Minute, "the Agent connects", func() bool { _, n := remote.connected(); return n > 0 })

	for _, way := range []struct {
		name    string
		ais     []string
		version string
		end     func(pids map[string]int)
	}{
		{"the system restarts its service", fakeAIs, "0.98.0", func(map[string]int) {
			switch runtime.GOOS {
			case "linux":
				if out, err := exec.Command("systemctl", "--user", "restart", service.Unit).CombinedOutput(); err != nil {
					t.Fatalf("%v: %s", err, out)
				}
			case "darwin":
				if out, err := exec.Command("launchctl", "kickstart", "-k", "gui/"+service.New("").UID+"/"+service.Label).CombinedOutput(); err != nil {
					t.Fatalf("%v: %s", err, out)
				}
			default: // Windows has no such order: it ends the program, and its supervisor starts another
				kill(worker())
			}
		}},
		{"the system ends the coding agents first", fakeAIs, "0.98.0", func(pids map[string]int) {
			for _, pid := range pids {
				kill(pid)
			}
			time.Sleep(codingagent.EndsWithin / 4)
			if runtime.GOOS == "windows" {
				kill(worker())
				return
			}
			process, _ := os.FindProcess(worker())
			_ = process.Signal(os.Interrupt)
		}},
		// An update waits for a command, as Antigravity's turns are, but not for a session.
		{"an update takes over", fakeAIs[:2], badRelease, func(map[string]int) {
			if runtime.GOOS != "linux" { // as each system does it (agent/update.go)
				runAgent(t, next, "--background", "--update-handoff")
				return
			}
			installed := service.New(badRelease)
			installed.Executable = next
			if _, err := installed.Enable(context.Background()); err != nil {
				t.Fatal(err)
			}
			stop()
		}},
	} {
		pids, sessions := remote.startsFakeAIs(t, way.ais, way.name, work, folder)
		_, hellos := remote.connected()
		way.end(pids)
		eventually(t, 2*time.Minute, way.name+": an Agent is back", func() bool {
			version, now := remote.connected()
			return now > hellos && version == way.version && worker() != 0
		})
		time.Sleep(2 * codingagent.EndsWithin)
		if told := ends(); len(told) != 0 {
			t.Fatalf("%s: the Relay was told that they ended: %v", way.name, told)
		}
		for name, pid := range pids {
			if lifeline.StartedAt(pid) != "" {
				t.Errorf("%s: %s runs on", way.name, name)
			}
		}
		for _, session := range sessions {
			if _, failure := remote.call(t, way.name+session, "agent_session_read", map[string]any{"session": session}); !strings.Contains(failure, "AGENT_SESSION_NOT_FOUND") {
				t.Errorf("%s: its session: %q", way.name, failure)
			}
		}
		t.Logf("%s: the Relay heard of no end, and an Agent is back", way.name)
	}

	// One that fails while its Agent stays is told of, as ever.
	pids, _ := remote.startsFakeAIs(t, fakeAIs, "at the end", work, folder)
	for _, pid := range pids {
		kill(pid)
	}
	eventually(t, 10*time.Second, "all three ends are told", func() bool { return len(ends()) == len(fakeAIs) })
}

// inheritedByServices gives what the system starts these variables of the test's.
func inheritedByServices(t *testing.T, names ...string) {
	t.Helper()
	for _, name := range names {
		var set, unset *exec.Cmd
		switch runtime.GOOS {
		case "linux":
			set = exec.Command("systemctl", "--user", "set-environment", name+"="+os.Getenv(name))
			unset = exec.Command("systemctl", "--user", "unset-environment", name)
		case "darwin":
			set = exec.Command("launchctl", "setenv", name, os.Getenv(name))
			unset = exec.Command("launchctl", "unsetenv", name)
		default:
			return // what starts there is started by the test's own Agent
		}
		if out, err := set.CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		t.Cleanup(func() { _ = unset.Run() })
	}
}
