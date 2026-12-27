package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/control"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/service"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/trial"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/config"
)

// The real programs and the real way of an update, on each system:
//
//	REMOTEARC_TEST_GO_BACK=system    this computer's own launchd, systemd or
//	                                 Windows login service, in the account's own
//	                                 home folder; only for a machine without an
//	                                 Agent, such as CI's
//	REMOTEARC_TEST_GO_BACK=stand-in  Linux without systemd, in a folder of its own
//
// REMOTEARC_TEST_OLD_AGENT is the Agent to update from: a published release
// (0.9.1), which is downloaded, or the path of a program. Without it, one is
// built from this source. REMOTEARC_TEST_OFFLINE is how long the new release has
// no network at first (4m).
const badRelease = "0.99.0"

// turnedAway is a service that knows which release the background service of
// this computer runs, and answers every one but badRelease.
type turnedAway struct {
	mu      sync.Mutex
	offline bool
	hellos  []map[string]any
	refused int // attempts of badRelease that reached the service
	home    string
}

func (s *turnedAway) registered() string {
	b, _ := os.ReadFile(filepath.Join(s.home, ".remotearc", "agent", "go-runtime.json"))
	var reg service.Registration
	_ = json.Unmarshal(b, &reg)
	return reg.Version
}

func (s *turnedAway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	offline := s.offline
	s.mu.Unlock()
	if offline {
		panic(http.ErrAbortHandler) // the connection breaks, as without a network
	}
	if r.URL.Path != "/agent" {
		_, _ = w.Write([]byte(`{"ok":true}`))
		return
	}
	if s.registered() == badRelease {
		s.mu.Lock()
		s.refused++
		s.mu.Unlock()
		w.WriteHeader(http.StatusNotFound)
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
		if device, ok := frame["device"].(map[string]any); ok && frame["type"] == "hello" {
			s.mu.Lock()
			s.hellos = append(s.hellos, device)
			s.mu.Unlock()
			_ = conn.WriteJSON(map[string]any{"type": "clock", "now": time.Now().UnixMilli()})
		}
	}
}

func (s *turnedAway) set(offline bool) { s.mu.Lock(); s.offline = offline; s.mu.Unlock() }
func (s *turnedAway) count() (hellos, refused int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.hellos), s.refused
}

func eventually(t *testing.T, limit time.Duration, what string, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(limit); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		if done() {
			return
		}
	}
	t.Fatalf("%s: not within %s", what, limit)
}

// buildAgent is this source as a program, or the one that REMOTEARC_TEST_AGENT names: a
// packaged Agent that is tried before anybody gets it (try-agent-candidate.sh).
func buildAgent(t *testing.T, version string) string {
	t.Helper()
	if packaged := os.Getenv("REMOTEARC_TEST_AGENT"); packaged != "" {
		return packaged
	}
	name := "remotelink"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path := filepath.Join(t.TempDir(), name)
	out, err := exec.Command("go", "build", "-ldflags", "-X main.version="+version, "-o", path, "../../cmd/remotelink").CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	return path
}

// publishedAgent downloads a release's program for this computer, and checks it
// against the published checksums.
func publishedAgent(t *testing.T, version string) string {
	t.Helper()
	get := func(name string) []byte {
		response, err := http.Get("https://github.com/Remote-Arc/remote-arc/releases/download/remotelink-v" + version + "/" + name)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		if err != nil || response.StatusCode != http.StatusOK {
			t.Fatalf("%s: HTTP %d %v", name, response.StatusCode, err)
		}
		return body
	}
	var manifest struct{ Checksums map[string]string }
	if err := json.Unmarshal(get("go-binaries.json"), &manifest); err != nil {
		t.Fatal(err)
	}
	name, path := "remotelink-v"+version+"-"+runtime.GOOS+"-"+runtime.GOARCH, filepath.Join(t.TempDir(), "remotelink")
	if runtime.GOOS == "windows" {
		name, path = name+".exe", path+".exe"
	}
	program := get(name)
	if sum := sha256.Sum256(program); hex.EncodeToString(sum[:]) != manifest.Checksums[name] {
		t.Fatalf("%s is not the published one", name)
	}
	if err := os.WriteFile(path, program, 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

// agentToStartWith is the program that named asks for: a published release, a
// path, or without either an older release of this source.
func agentToStartWith(t *testing.T, named string) string {
	t.Helper()
	switch {
	case named == "":
		return buildAgent(t, "0.98.0")
	case !strings.ContainsAny(named, `/\`):
		return publishedAgent(t, named)
	}
	return named
}

func runAgent(t *testing.T, program string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.WaitDelay = time.Second
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v: %v\n%s", filepath.Base(program), args, err, out)
	}
	return string(out)
}

// onThisComputer prepares the test for the background service that the variable
// asks for (above), and skips it without one.
func onThisComputer(t *testing.T, variable string) {
	t.Helper()
	switch os.Getenv(variable) {
	case "":
		t.Skip("takes minutes and installs a background service; see " + variable)
	case "stand-in":
		t.Setenv("REMOTEARC_HOME", t.TempDir())
		// An Agent that starts adds itself to the Claude Code and Codex it finds.
		// The ones of whoever runs this test are left alone.
		t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
		t.Setenv("CODEX_HOME", t.TempDir())
		useStandIn(t)
	case "system":
		if _, err := os.Stat(config.Dir()); !os.IsNotExist(err) {
			t.Fatalf("%s is there: this test is not for a computer that has an Agent", config.Dir())
		}
		// As if no Agent had been here, for the test after this one. Windows
		// does not delete a program that has not quite ended.
		t.Cleanup(func() {
			for i := 0; i < 60 && os.RemoveAll(config.Dir()) != nil; i++ {
				time.Sleep(500 * time.Millisecond)
			}
			for _, entry := range []string{".config/systemd/user/" + service.Unit, "Library/LaunchAgents/" + service.Label + ".plist"} {
				_ = os.Remove(filepath.Join(config.Home(), entry))
			}
		})
	default:
		t.Fatal(variable + " is system or stand-in")
	}
}

func TestARealUpdateThatCannotConnectGoesBack(t *testing.T) {
	onThisComputer(t, "REMOTEARC_TEST_GO_BACK")
	offlineFor, _ := time.ParseDuration(os.Getenv("REMOTEARC_TEST_OFFLINE"))
	old := agentToStartWith(t, os.Getenv("REMOTEARC_TEST_OLD_AGENT"))
	oldVersion := strings.TrimSpace(runAgent(t, old, "--version"))
	update := buildAgent(t, badRelease)

	remote := &turnedAway{home: config.Home()}
	server := httptest.NewServer(remote)
	defer server.Close()
	dir := filepath.Join(config.Dir(), "agent")
	path := filepath.Join(config.Dir(), "config.json")
	on := true
	if err := config.Save(config.Config{DeviceID: "computer", DeviceToken: "private-token", DeviceName: "Desk",
		Origin: server.URL, Mode: "managed", BackgroundEnabled: &on}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if t.Failed() {
			for _, name := range []string{"agent.log", "agent-error.log", "agent-update.log"} {
				b, _ := os.ReadFile(filepath.Join(config.Dir(), "logs", name))
				t.Logf("%s:\n%s", name, b[max(0, len(b)-4000):])
			}
		}
		_ = exec.Command(old, "--stop").Run()
	})

	version := func() string {
		status, err := control.Request(context.Background(), dir, "GET", "/status")
		if err != nil {
			return ""
		}
		v, _ := status["version"].(string)
		return v
	}
	connects := func(limit time.Duration, what string) {
		t.Helper()
		before, _ := remote.count()
		eventually(t, limit, what, func() bool {
			now, _ := remote.count()
			return now > before && version() == oldVersion
		})
	}

	runAgent(t, old, "--background", "--update-handoff")
	connects(time.Minute, "the old release in the background")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	// The update, as each system does it (agent/update.go).
	remote.set(offlineFor > 0)
	if runtime.GOOS == "linux" {
		next := service.New(badRelease)
		next.Executable = update
		if _, err := next.Enable(context.Background()); err != nil {
			t.Fatal(err)
		}
		if _, err := control.Request(context.Background(), dir, "POST", "/stop"); err != nil {
			t.Fatal(err)
		}
	} else {
		runAgent(t, update, "--background", "--update-handoff")
	}
	eventually(t, time.Minute, "the update runs", func() bool { return version() == badRelease })
	if offlineFor > 0 {
		t.Logf("%s runs without a network for %s", badRelease, offlineFor)
		for until := time.Now().Add(offlineFor); time.Now().Before(until); time.Sleep(time.Second) {
			if v := remote.registered(); v != badRelease {
				t.Fatalf("v%s is back, and all that was missing was the network", v)
			}
		}
		if version() != badRelease {
			t.Fatal("the update stopped while the network was away")
		}
		remote.set(false)
	}

	since := time.Now()
	connects(5*time.Minute, "the old release is back and connected")
	_, refused := remote.count()
	t.Logf("v%s was back %s after the service first turned v%s away, %d attempts", oldVersion, time.Since(since).Round(time.Second), badRelease, refused)
	if refused < 3 {
		t.Fatalf("went back after %d attempts", refused)
	}
	if after, err := os.ReadFile(path); err != nil || string(after) != string(before) {
		t.Fatalf("the pairing and settings changed: %v\nbefore %s\nafter  %s", err, before, after)
	}
	if !trial.WentBack(dir, badRelease) {
		t.Fatal("nothing says that the update was taken back")
	}
	if _, err := os.Stat(filepath.Join(config.Dir(), "config-before-update.json")); !os.IsNotExist(err) {
		t.Fatal("the copy of the credential is still there")
	}
	if os.Getenv("REMOTEARC_TEST_OLD_AGENT") == "" { // else a release from before it could say so
		remote.mu.Lock()
		said := remote.hellos[len(remote.hellos)-1]["updateWentBack"]
		remote.mu.Unlock()
		if said != badRelease {
			t.Fatalf("the old release says %v gave way", said)
		}
	}
	inService := func() bool {
		var status struct{ Recovery service.Status }
		_ = json.Unmarshal([]byte(runAgent(t, old, "--status")), &status)
		return status.Recovery.Enabled && status.Recovery.Active && status.Recovery.Version == oldVersion
	}
	eventually(t, 30*time.Second, "the old release's own service", inService)

	// Its supervisor works: it starts a worker that was cut off again.
	status, err := control.Request(context.Background(), dir, "GET", "/status")
	if err != nil {
		t.Fatal(err)
	}
	worker, err := os.FindProcess(int(status["pid"].(float64)))
	if err != nil {
		t.Fatal(err)
	}
	if err := worker.Kill(); err != nil {
		t.Fatal(err)
	}
	connects(time.Minute, "a worker of the old release after the last one was cut off")

	// The desktop app and npx start the new release again: it stays away.
	if out, err := exec.Command(update).CombinedOutput(); err == nil || !strings.Contains(string(out), "could not connect") {
		t.Fatalf("%v\n%s", err, out)
	}
	if version() != oldVersion {
		t.Fatal("the release that gave way took over again")
	}
}
