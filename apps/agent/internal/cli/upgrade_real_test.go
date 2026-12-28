package cli

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/control"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/service"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/trial"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/execution"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// callingService is a service that every release connects to, and that calls
// tools as the Relay does.
type callingService struct {
	mu      sync.Mutex
	conn    *websocket.Conn
	version string // of the Agent connected last, and what it can do
	able    []any
	// connections is how many times an Agent has connected.
	connections int
	answers     map[string]map[string]any
	ends        []map[string]any // what it was told of coding agents that ended
}

func (s *callingService) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/agent" {
		_, _ = w.Write([]byte(`{"ok":true}`))
		return
	}
	conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	for {
		var frame map[string]any
		if conn.ReadJSON(&frame) != nil {
			return
		}
		s.mu.Lock()
		device, _ := frame["device"].(map[string]any)
		id, _ := frame["id"].(string)
		switch {
		case frame["type"] == "hello" && device != nil:
			// An Agent says hello again on the same line, as when a background
			// command starts: only a new line is another connection.
			if s.conn != conn {
				s.conn, s.connections = conn, s.connections+1
			}
			s.version, _ = device["agentVersion"].(string)
			s.able, _ = frame["capabilities"].([]any)
			_ = conn.WriteJSON(map[string]any{"type": "clock", "now": time.Now().UnixMilli()})
		case frame["type"] == "result" && id != "":
			s.answers[id] = frame
		case frame["type"] == "agent_process_ended", frame["exited"] == true:
			s.ends = append(s.ends, frame)
		}
		s.mu.Unlock()
	}
}

func (s *callingService) connected() (version string, connections int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.version, s.connections
}

func (s *callingService) can(capability string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Contains(s.able, any(capability))
}

// call is the answer of the Agent that is connected, or its error.
func (s *callingService) call(t *testing.T, id, tool string, arguments map[string]any) (answer map[string]any, failure string) {
	t.Helper()
	s.mu.Lock()
	err := s.conn.WriteJSON(map[string]any{"type": "call", "id": id, "tool": tool, "arguments": arguments,
		"policy":     protocol.Policy{KeepDeleted: &protocol.KeepDeleted{Enabled: true, Documents: true}},
		"expires_at": time.Now().Add(time.Minute).UTC().Format(time.RFC3339Nano)})
	s.mu.Unlock()
	if err != nil {
		t.Fatalf("%s: %v", tool, err)
	}
	var frame map[string]any
	eventually(t, time.Minute, tool+" answers", func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		frame = s.answers[id]
		return frame != nil
	})
	if failure, _ = frame["error"].(string); failure != "" {
		return nil, failure
	}
	raw, _ := json.Marshal(frame["result"])
	var result struct{ Content []struct{ Text string } }
	if json.Unmarshal(raw, &result) != nil || len(result.Content) == 0 {
		// The tools that only the Relay calls answer without a text for an AI.
		if json.Unmarshal(raw, &answer) == nil && len(answer) > 0 {
			return answer, ""
		}
		t.Fatalf("%s: %s", tool, raw)
	}
	if json.Unmarshal([]byte(result.Content[0].Text), &answer) != nil {
		return nil, result.Content[0].Text
	}
	return answer, ""
}

// startsWithTheSystem is every entry of this computer that starts an Agent.
func startsWithTheSystem(t *testing.T) []string {
	t.Helper()
	list := map[string][]string{
		"windows": {"reg.exe", "query", `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`},
		"darwin":  {"launchctl", "list"},
		"linux":   {"systemctl", "--user", "list-unit-files", "--state=enabled", "--no-legend"},
	}[runtime.GOOS]
	out, err := exec.Command(list[0], list[1:]...).CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %v\n%s", list, err, out)
	}
	return entriesOfAnAgent(runtime.GOOS, string(out))
}

// entriesOfAnAgent picks them from what the system lists. launchctl also lists
// each app while it is open, as application.<its identifier>.<numbers>: the
// desktop app that has just updated itself is open, and starts nothing by that.
func entriesOfAnAgent(system, list string) []string {
	found := []string{}
	for _, line := range strings.Split(list, "\n") {
		if words := strings.Fields(line); system == "darwin" && len(words) > 0 &&
			strings.HasPrefix(words[len(words)-1], "application.app.remotearc.desktop.") {
			continue
		}
		name := strings.ToLower(strings.ReplaceAll(line, " ", ""))
		if strings.Contains(name, "remotearc") || strings.Contains(name, "remotelink") {
			found = append(found, strings.TrimSpace(line))
		}
	}
	return found
}

// keepsWhatIsDeleted checks that a document deleted by a command of the AI comes
// back, on the disk and with the programs of this computer.
func (s *callingService) keepsWhatIsDeleted(t *testing.T) {
	t.Helper()
	if !s.can(execution.DeletedFilesCapability) {
		t.Log("this release keeps no deleted files")
		return
	}
	folder, err := os.MkdirTemp(config.Home(), "upgrade-test-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(folder)
	document := filepath.Join(folder, "letter.docx")
	if err := os.WriteFile(document, []byte("a letter"), 0o600); err != nil {
		t.Fatal(err)
	}
	command := "rm '" + document + "'"
	if runtime.GOOS == "windows" {
		command = `del "` + document + `"`
	}
	answer, failure := s.call(t, "delete", "start_process", map[string]any{"command": command})
	deleted, _ := answer["deleted_files"].(map[string]any)
	id, _ := deleted["undo_id"].(string)
	if _, err := os.Stat(document); !os.IsNotExist(err) || id == "" {
		t.Fatalf("the document was not deleted and kept: %v %v %s", err, answer, failure)
	}
	if answer, failure = s.call(t, "restore", "restore_deleted_files", map[string]any{"id": id}); failure != "" {
		t.Fatalf("%v %s", answer, failure)
	}
	if b, err := os.ReadFile(document); err != nil || string(b) != "a letter" {
		t.Fatalf("the document did not come back: %q %v", b, err)
	}
	t.Log("a document that a command deleted came back")
}

// onThisScreen pauses or resumes the AI on this computer's screen, as the desktop
// app's menu does (apps/desktop/src-tauri/src/agent.rs).
func onThisScreen(t *testing.T, dir, what string) {
	t.Helper()
	var local control.Endpoint
	raw, err := os.ReadFile(filepath.Join(dir, "control.json"))
	if err != nil || json.Unmarshal(raw, &local) != nil {
		t.Fatalf("control.json: %v", err)
	}
	request, err := http.NewRequest(http.MethodPost, local.URL+"/desktop/"+what, nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+local.Token)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("%s: HTTP %d", what, response.StatusCode)
	}
}

// keepsAPause checks that an AI paused on this computer's screen is still paused
// after its Agent was cut off and started again.
func (s *callingService) keepsAPause(t *testing.T, dir string) {
	t.Helper()
	paused := func() (known, paused bool, pid int) {
		status, err := control.Request(context.Background(), dir, "GET", "/status")
		if err != nil {
			return false, false, 0
		}
		desktop, known := status["desktop"].(map[string]any)
		paused, _ = desktop["ai_paused"].(bool)
		number, _ := status["pid"].(float64)
		return known, paused, int(number)
	}
	known, _, worker := paused()
	if !known || !s.can(execution.DeletedFilesCapability) { // both are new in 0.9.9
		t.Log("no screen to pause the AI on here, or a release that forgets it")
		return
	}
	onThisScreen(t, dir, "pause")
	eventually(t, 5*time.Second, "the pause is on the disk", func() bool {
		_, err := os.Stat(config.AIPausePath())
		return err == nil
	})
	process, err := os.FindProcess(worker)
	if err != nil {
		t.Fatal(err)
	}
	if err := process.Kill(); err != nil {
		t.Fatal(err)
	}
	eventually(t, time.Minute, "a new worker, with the AI still paused", func() bool {
		_, paused, now := paused()
		return now != 0 && now != worker && paused
	})
	onThisScreen(t, dir, "resume")
	t.Log("the AI was still paused on the screen after the Agent was cut off")
}

// A release takes over from the one published before it, with the real programs
// and this computer's own background service, as in go_back_real_test.go:
//
//	REMOTEARC_TEST_UPGRADE       system or stand-in, as REMOTEARC_TEST_GO_BACK
//	REMOTEARC_TEST_UPGRADE_FROM  the Agents to start with, one after the other,
//	                             each as REMOTEARC_TEST_OLD_AGENT, with a comma
//	                             between them
//	REMOTEARC_TEST_UPGRADE_TO    the program that takes over; without it,
//	                             REMOTEARC_TEST_AGENT or one built from this source
//	REMOTEARC_TEST_INSTALL       a program and its arguments, one to a line, that
//	                             installs the desktop app over the old one while
//	                             a command runs. Both paths above are then the
//	                             Agent in the app, and it is started as the app
//	                             starts it
func TestAnUpgradeFromAPublishedReleaseKeepsWhatRuns(t *testing.T) {
	for _, from := range strings.Split(os.Getenv("REMOTEARC_TEST_UPGRADE_FROM"), ",") {
		t.Run("from "+filepath.Base(from), func(t *testing.T) { upgradeKeepsWhatRuns(t, from) })
	}
}

func upgradeKeepsWhatRuns(t *testing.T, from string) {
	onThisComputer(t, "REMOTEARC_TEST_UPGRADE")
	old := agentToStartWith(t, from)
	next := os.Getenv("REMOTEARC_TEST_UPGRADE_TO")
	if next == "" {
		next = buildAgent(t, badRelease)
	}
	install := strings.Split(strings.TrimSpace(os.Getenv("REMOTEARC_TEST_INSTALL")), "\n")
	fromApp := install[0] != ""

	remote := &callingService{answers: map[string]map[string]any{}}
	server := httptest.NewServer(remote)
	defer server.Close()
	dir, path := filepath.Join(config.Dir(), "agent"), filepath.Join(config.Dir(), "config.json")
	on := true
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

	// runs waits until version is connected and set to run in the background,
	// and checks that nothing else starts with the system.
	runs := func(version, what string) {
		t.Helper()
		began, restored := time.Now(), false
		var last string
		t.Cleanup(func() {
			if t.Failed() {
				t.Logf("%s: %s", what, last)
			}
		})
		eventually(t, 2*time.Minute, what, func() bool {
			local, err := control.Request(context.Background(), dir, "GET", "/status")
			if err != nil {
				return false
			}
			connected, _ := remote.connected()
			var status struct{ Recovery service.Status }
			last = runAgent(t, next, "--status")
			_ = json.Unmarshal([]byte(last), &status)
			here := local["version"] == version && connected == version && status.Recovery.Enabled &&
				status.Recovery.Version == version
			if here && !status.Recovery.Active && fromApp && runtime.GOOS == "windows" && !restored && time.Since(began) > 20*time.Second {
				// What the desktop app does then (apps/desktop/src-tauri/src/background.rs).
				restored = true
				_ = exec.Command("wscript.exe", "//B", "//Nologo", filepath.Join(dir, "windows-autostart.vbs")).Start()
			}
			return here && status.Recovery.Active
		})
		if restored {
			t.Logf("%s: the app had to start the supervisor again", what)
			if !olderRelease(version, "0.9.9") { // since then the Agent sees to it (lease.AcquireWhenLeft)
				t.Error("v" + version + " did not keep its supervisor")
			}
		}
		if entries := startsWithTheSystem(t); len(entries) != 1 {
			t.Fatalf("%s: %d entries start an Agent: %q", what, len(entries), entries)
		}
		t.Logf("%s: v%s is connected and the one thing that starts by itself", what, version)
	}
	// opens starts program as the desktop app and npx do: it takes over from an
	// older Agent, and is the Agent itself until quit ends it.
	opens := func(program string, arguments ...string) (quit func()) {
		t.Helper()
		cmd := exec.Command(program, arguments...)
		cmd.Env = append(os.Environ(), "REMOTEARC_PAIRING_JSON=1")
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		ended := make(chan struct{})
		go func() { _ = cmd.Wait(); close(ended) }()
		quit = sync.OnceFunc(func() { _ = cmd.Process.Kill(); <-ended })
		t.Cleanup(quit)
		return quit
	}

	oldVersion := strings.TrimSpace(runAgent(t, old, "--version"))
	if fromApp {
		opens(old)
	} else {
		runAgent(t, old, "--background", "--update-handoff")
	}
	runs(oldVersion, "before the upgrade")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	// While the AI's command runs, nothing takes over.
	command := "sleep 300"
	if runtime.GOOS == "windows" {
		command = "ping -n 300 127.0.0.1"
	}
	started, failure := remote.call(t, "start", "start_process", map[string]any{"command": command, "background": true})
	process, _ := started["process_id"].(string)
	if process == "" {
		t.Fatalf("no command was started: %v %s", started, failure)
	}
	if fromApp {
		if out, err := exec.Command(install[0], install[1:]...).CombinedOutput(); err != nil {
			t.Fatalf("%q: %v\n%s", install, err, out)
		}
	}
	newVersion := strings.TrimSpace(runAgent(t, next, "--version"))
	if !olderRelease(oldVersion, newVersion) {
		t.Fatalf("v%s to v%s is no upgrade", oldVersion, newVersion)
	}
	_, hellos := remote.connected()
	if !fromApp { // the Dashboard updates only an Agent that the system started
		refused := "AGENT_UPDATE_BUSY"
		if strings.Contains(newVersion, "-") { // and never to a candidate
			refused = "AGENT_UPDATE_INVALID_VERSION"
		}
		if _, failure := remote.call(t, "update", "update_agent", map[string]any{"version": newVersion}); !strings.Contains(failure, refused) {
			t.Fatalf("an update from the Dashboard: %q", failure)
		}
	}
	if out, err := exec.Command(next).CombinedOutput(); err == nil || !strings.Contains(string(out), "was kept") {
		t.Fatalf("v%s was started: %v\n%s", newVersion, err, out)
	}
	status, failure := remote.call(t, "status", "process_status", map[string]any{"process_id": process})
	if status["status"] != "running" {
		t.Fatalf("the command did not go on: %v %s", status, failure)
	}
	if version, now := remote.connected(); version != oldVersion || now != hellos {
		t.Fatalf("v%s is connected, for the %d. time and not the %d.", version, now, hellos)
	}
	t.Logf("a command ran on in v%s, and v%s waited", oldVersion, newVersion)

	// Once it has ended, the new release takes over.
	if _, failure := remote.call(t, "stop", "stop_process", map[string]any{"process_id": process}); failure != "" {
		t.Fatal(failure)
	}
	switch {
	case fromApp:
		opens(next)
	case runtime.GOOS == "linux": // as each system does it (agent/update.go)
		installed := service.New(newVersion)
		installed.Executable = next
		if _, err := installed.Enable(context.Background()); err != nil {
			t.Fatal(err)
		}
		if _, err := control.Request(context.Background(), dir, "POST", "/stop"); err != nil {
			t.Fatal(err)
		}
	default:
		runAgent(t, next, "--background", "--update-handoff")
	}
	runs(newVersion, "after the upgrade")
	if after, err := os.ReadFile(path); err != nil || string(after) != string(before) {
		t.Fatalf("the pairing and settings changed: %v\nbefore %s\nafter  %s", err, before, after)
	}
	answer, failure := remote.call(t, "echo", "start_process", map[string]any{"command": "echo it works"})
	if out, _ := answer["stdout"].(string); !strings.Contains(out, "it works") {
		t.Fatalf("a command on v%s: %v %s", newVersion, answer, failure)
	}
	remote.keepsWhatIsDeleted(t)
	time.Sleep(trial.Alive + 10*time.Second)
	runs(newVersion, "a minute later")

	// Back by hand, with the copy that this computer kept, and up again. The
	// terminal or the app that did it is closed: the background goes on.
	kept, _ := filepath.Glob(filepath.Join(dir, "bin", "go-"+oldVersion, "remotelink*"))
	if len(kept) == 0 {
		kept, _ = filepath.Glob(filepath.Join(dir, "bin", "go-"+oldVersion, "*.app", "Contents", "MacOS", "remotelink"))
	}
	if len(kept) != 1 {
		t.Fatalf("v%s was not kept: %q", oldVersion, kept)
	}
	for _, change := range []struct{ version, program, how string }{
		{oldVersion, kept[0], "--force-update"},
		{newVersion, next, ""},
	} {
		quit := opens(change.program, strings.Fields(change.how)...)
		runs(change.version, "by hand to v"+change.version)
		_, hellos := remote.connected()
		quit()
		eventually(t, time.Minute, "v"+change.version+" connects from the background", func() bool {
			version, now := remote.connected()
			return version == change.version && now > hellos
		})
		runs(change.version, "with its window closed")
	}
	remote.keepsAPause(t, dir)
	if after, err := os.ReadFile(path); err != nil || string(after) != string(before) {
		t.Fatalf("there and back changed the pairing or settings: %v\nbefore %s\nafter  %s", err, before, after)
	}
}
