package cli

import (
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/agent"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/control"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/service"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
)

// A background command goes on, with its number and all of its output, while its
// Agent is cut off, updated and updated again, and ends with an Agent that is stopped.
// It runs with the real programs and this computer's own background service, as
// upgrade_real_test.go does:
//
//	REMOTEARC_TEST_COMMANDS  system or stand-in, as REMOTEARC_TEST_GO_BACK
func TestACommandGoesOnThroughAnUpdate(t *testing.T) {
	onThisComputer(t, "REMOTEARC_TEST_COMMANDS")
	remote := &callingService{answers: map[string]map[string]any{}}
	server := httptest.NewServer(remote)
	defer server.Close()
	dir, on := filepath.Join(config.Dir(), "agent"), true
	if err := config.Save(config.Config{DeviceID: "computer", DeviceToken: "private-token", DeviceName: "Desk",
		Origin: server.URL, Mode: "managed", BackgroundEnabled: &on}); err != nil {
		t.Fatal(err)
	}
	first, second := buildAgent(t, "99.0.0"), buildAgent(t, "99.0.1")
	t.Cleanup(func() {
		if t.Failed() {
			b, _ := os.ReadFile(filepath.Join(config.Dir(), "logs", "agent.log"))
			t.Logf("agent.log:\n%s", b[max(0, len(b)-4000):])
		}
		_ = exec.Command(second, "--stop").Run()
	})
	// connected waits for a worker of version that is not the one before it.
	connected := func(version string, before float64) (worker float64) {
		t.Helper()
		_, hellos := remote.connected()
		eventually(t, 2*time.Minute, "v"+version+" is connected", func() bool {
			status, err := control.Request(context.Background(), dir, "GET", "/status")
			if err != nil || status["version"] != version || status["connected"] != true {
				return false
			}
			worker, _ = status["pid"].(float64)
			here, now := remote.connected()
			return worker != before && here == version && now >= hellos
		})
		return worker
	}
	calls := 0
	ask := func(tool string, arguments map[string]any) map[string]any {
		t.Helper()
		calls++
		answer, failure := remote.call(t, fmt.Sprint(tool, calls), tool, arguments)
		if failure != "" {
			t.Fatalf("%s: %s", tool, failure)
		}
		return answer
	}

	runAgent(t, first, "--background", "--update-handoff")
	worker := connected("99.0.0", 0)
	command := "i=0; while [ $i -lt 900 ]; do i=$((i+1)); echo line $i.; sleep 1; done"
	if runtime.GOOS == "windows" {
		command = "for /l %i in (1,1,900) do @(echo line %i.& ping -n 2 127.0.0.1 >nul)"
	}
	start := map[string]any{"command": command, "background": true}
	started := ask("start_process", start)
	id := started["process_id"]
	// printed checks that the command goes on and that no line of it is missing.
	printed := 0
	goesOn := func(when string) {
		t.Helper()
		enough := printed + 3
		eventually(t, time.Minute, "the command goes on "+when, func() bool {
			out, _ := ask("process_output", map[string]any{"process_id": id})["stdout"].(string)
			lines := strings.Fields(strings.ReplaceAll(out, "line ", ""))
			for i, line := range lines {
				if line != fmt.Sprint(i+1, ".") && i < len(lines)-1 {
					t.Fatalf("%s: line %d is %q", when, i+1, line)
				}
			}
			printed = len(lines)
			return printed >= enough
		})
		status := ask("process_status", map[string]any{"process_id": id})
		if status["status"] != "running" || status["pid"] != started["pid"] || status["started_at"] != started["started_at"] {
			t.Fatalf("%s: %v, and not %v", when, status, started)
		}
		t.Logf("%s: the command goes on at line %d", when, printed)
	}
	goesOn("at first")

	process, err := os.FindProcess(int(worker))
	if err != nil {
		t.Fatal(err)
	}
	if err = process.Kill(); err != nil {
		t.Fatal(err)
	}
	worker = connected("99.0.0", worker)
	goesOn("after its Agent was cut off")

	if runtime.GOOS == "linux" { // as each system does it (agent/update.go)
		installed := service.New("99.0.1")
		installed.Executable = second
		if _, err := installed.Enable(context.Background()); err != nil {
			t.Fatal(err)
		}
		if _, err := control.Request(context.Background(), dir, "POST", control.StopToReplace); err != nil {
			t.Fatal(err)
		}
	} else {
		runAgent(t, second, "--background", "--update-handoff")
	}
	worker = connected("99.0.1", worker)
	goesOn("after an update")

	if stopped := ask("stop_process", map[string]any{"process_id": id}); stopped["status"] == "running" {
		t.Fatalf("it does not stop: %v", stopped)
	}
	watched := func() int { found, _ := filepath.Glob(filepath.Join(agent.CommandsDir(), "*")); return len(found) }
	eventually(t, 30*time.Second, "nothing of it is left", func() bool { return watched() == 0 })

	mark := filepath.Join(config.Home(), "command-goes-on")
	defer os.Remove(mark)
	command = "while true; do date > '" + mark + "'; sleep 0.2; done"
	if runtime.GOOS == "windows" {
		command = `for /l %i in (1,1,9000) do @(echo %i> "` + mark + `"& ping -n 1 127.0.0.1 >nul)`
	}
	ask("start_process", map[string]any{"command": command, "background": true})
	eventually(t, 30*time.Second, "the second command runs", func() bool { _, err := os.Stat(mark); return err == nil })
	if watched() != 1 {
		t.Fatalf("%d watchers", watched())
	}
	runAgent(t, second, "--stop")
	_ = os.Remove(mark)
	time.Sleep(3 * time.Second)
	if _, err := os.Stat(mark); err == nil || watched() != 0 {
		t.Fatalf("a command goes on after --stop, and %d sockets are left", watched())
	}
}
