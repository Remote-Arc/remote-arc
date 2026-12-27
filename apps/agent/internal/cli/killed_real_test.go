package cli

import (
	"bufio"
	"fmt"
	"maps"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/lifeline"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
)

// fakeAI is a copy of this program under a coding agent's name. It starts a program
// of its own and works on whatever becomes of the Agent: it does not read that its
// input has ended, as Claude Code does not while it is in a turn.
func fakeAI() {
	name := strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe")
	work := func() {
		if os.Getenv(aiPart) != "server" {
			server := exec.Command(os.Args[0])
			server.Env = append(os.Environ(), aiPart+"=server")
			if err := server.Start(); err != nil {
				panic(err)
			}
			pids := fmt.Sprintf("%d %d", os.Getpid(), server.Process.Pid)
			file := filepath.Join(os.Getenv(aiFolder), name)
			_ = os.WriteFile(file+".part", []byte(pids), 0o600)
			_ = os.Rename(file+".part", file)
		}
		time.Sleep(3 * time.Minute)
	}
	switch {
	case os.Getenv(aiPart) == "server", name == "agy",
		name == "claude" && slices.Contains(os.Args, "--permission-prompt-tool=stdio"):
		work()
	case name == "codex" && slices.Contains(os.Args, "app-server"):
		for in := bufio.NewScanner(os.Stdin); in.Scan(); {
			switch {
			case strings.Contains(in.Text(), `"initialize"`):
				fmt.Println(`{"id":1,"result":{"userAgent":"remote_arc/0.180.0 (test)"}}`)
			case strings.Contains(in.Text(), `"thread/start"`):
				fmt.Println(`{"id":2,"result":{"thread":{"id":"01a2b4c7-530f-79b1-9e36-6cabfe868db7"}}}`)
			case strings.Contains(in.Text(), `"turn/start"`):
				work()
			}
		}
	}
	os.Exit(1) // the Agent also asks for its version and settings
}

// Where such a copy writes down what runs, and which part of it this is.
const (
	aiFolder = "REMOTEARC_TEST_AI_FOLDER"
	aiPart   = "REMOTEARC_TEST_AI_PART"
)

var fakeAIs = []string{"claude", "codex", "agy"}

// withFakeAIs has every Agent that starts find those three and no real one, and names
// the folder where they say what runs.
func withFakeAIs(t *testing.T) (folder string) {
	t.Helper()
	bin, folder := t.TempDir(), t.TempDir()
	self, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	suffix := map[bool]string{true: ".exe"}[runtime.GOOS == "windows"]
	for _, name := range fakeAIs {
		if err := os.WriteFile(filepath.Join(bin, name+suffix), self, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv(aiFolder, folder)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return folder
}

// startsFakeAIs has these work on a turn: Claude Code and Codex in a session,
// Antigravity as a command. It returns their processes and the sessions.
func (s *callingService) startsFakeAIs(t *testing.T, names []string, round, work, folder string) (pids map[string]int, sessions []string) {
	t.Helper()
	for i, name := range names {
		if name == "agy" {
			if _, failure := s.call(t, name+round, "start_process", map[string]any{"command": name, "cwd": work, "background": true,
				"announce": map[string]any{"tag": fmt.Sprintf("ar_%012x", i), "turn": 1}}); failure != "" {
				t.Fatal(failure)
			}
			continue
		}
		answer, failure := s.call(t, name+round, "agent_session_start", map[string]any{"agent": name, "tag": fmt.Sprintf("ar_%012x", i), "cwd": work,
			"mode": map[string]string{"claude": "acceptEdits", "codex": "workspace-write"}[name], "prompt": "work",
			"session_ref": map[string]string{"claude": "0d5a6f2e-1111-4a5b-8c6d-000000000001"}[name]})
		if failure != "" {
			t.Fatalf("%s: %s", name, failure)
		}
		session, _ := answer["session"].(string)
		sessions = append(sessions, session)
	}
	pids = map[string]int{}
	eventually(t, time.Minute, "all of them work", func() bool {
		for _, name := range names {
			b, _ := os.ReadFile(filepath.Join(folder, name))
			var one, two int
			if n, _ := fmt.Sscan(string(b), &one, &two); n != 2 || lifeline.StartedAt(one) == "" {
				return false // nothing yet, or what the one before it said
			}
			pids[name], pids[name+"'s server"] = one, two
		}
		return true
	})
	return pids, sessions
}

// An Agent that is killed takes its coding agents with it, and what they started.
// With REMOTEARC_TEST_KILLED set, as it builds the Agent: the real program, killed as
// the system kills one, on each system.
func TestAKilledAgentTakesItsCodingAgentsWithIt(t *testing.T) {
	if os.Getenv("REMOTEARC_TEST_KILLED") == "" {
		t.Skip("builds the Agent; see REMOTEARC_TEST_KILLED")
	}
	t.Setenv("REMOTEARC_HOME", t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	t.Setenv("CODEX_HOME", t.TempDir())
	folder := withFakeAIs(t)

	remote := &callingService{answers: map[string]map[string]any{}}
	server := httptest.NewServer(remote)
	defer server.Close()
	if err := config.Save(config.Config{DeviceID: "computer", DeviceToken: "private-token", DeviceName: "Desk", Origin: server.URL, Mode: "managed"}); err != nil {
		t.Fatal(err)
	}
	program, work := buildAgent(t, badRelease), t.TempDir()
	agent := exec.Command(program, "--foreground")
	if err := agent.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = agent.Process.Kill(); _ = agent.Wait() })
	eventually(t, time.Minute, "the Agent connects", func() bool { _, n := remote.connected(); return n > 0 })

	pids, _ := remote.startsFakeAIs(t, fakeAIs, "once", work, folder)
	sleep := map[bool]string{true: "ping -n 180 127.0.0.1", false: "sleep 180"}[runtime.GOOS == "windows"]
	plain, failure := remote.call(t, "plain", "start_process", map[string]any{"command": sleep, "background": true})
	if failure != "" {
		t.Fatal(failure)
	}
	command, _ := plain["pid"].(float64)

	ends := func(pid int) {
		if process, err := os.FindProcess(pid); err == nil && lifeline.StartedAt(pid) != "" {
			_ = process.Kill()
		}
	}
	for _, pid := range append(slices.Collect(maps.Values(pids)), int(command)) {
		t.Cleanup(func() { ends(pid) })
	}
	running := func() (names []string) {
		for name, pid := range pids {
			if lifeline.StartedAt(pid) != "" {
				names = append(names, name)
			}
		}
		slices.Sort(names)
		return names
	}
	if len(running()) != len(pids) {
		t.Fatalf("before: only %q run", running())
	}

	if err := agent.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	began := time.Now()
	_ = agent.Wait()
	for len(running()) > 0 {
		if time.Since(began) > 10*time.Second {
			t.Fatalf("%q run on without their Agent", running())
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Logf("Claude Code, Codex, Antigravity and what they started were gone %v after the Agent", time.Since(began).Round(10*time.Millisecond))
	// A command that no coding agent is runs on for now, as before.
	time.Sleep(time.Second)
	if lifeline.StartedAt(int(command)) == "" {
		t.Error("another command of this Agent's was ended as well")
	}
	if left := lifeline.EndLeft(); left != 0 {
		t.Errorf("%d were left for the next Agent", left)
	}
}
