package main

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/control"
)

const runAgentEnv = "REMOTEARC_TEST_RUN_AGENT"

// TestMain lets a test start this binary as the Agent itself, in its own
// process. --foreground keeps a newly paired one from adding itself to the
// computer's background services; it changes nothing else here.
func TestMain(m *testing.M) {
	if os.Getenv(runAgentEnv) == "1" {
		os.Args = []string{"remotelink", "--foreground"}
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// startAgent runs the Agent as the desktop app does: no terminal, and its
// output read through a pipe. Its home is empty but for config, and nothing it
// does reaches the computer's own settings or services.
func startAgent(t *testing.T, home, origin string, config map[string]any) (*exec.Cmd, *os.File, <-chan error) {
	t.Helper()
	if config != nil {
		dir := filepath.Join(home, ".remotearc")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		body, _ := json.Marshal(config)
		if err := os.WriteFile(filepath.Join(dir, "config.json"), body, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	read, write, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(self)
	cmd.Env = append(os.Environ(), runAgentEnv+"=1", "REMOTEARC_PAIRING_JSON=1", "REMOTEARC_ORIGIN="+origin,
		"REMOTEARC_HOME="+home, "HOME="+home, "USERPROFILE="+home, "LOCALAPPDATA="+home, "APPDATA="+home, "PATH="+home)
	cmd.Stdout = write
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	write.Close()
	ended := make(chan error, 1)
	go func() { ended <- cmd.Wait() }()
	t.Cleanup(func() { _ = cmd.Process.Kill(); read.Close() })
	return cmd, read, ended
}

// readUntil reads the Agent's output up to the line that holds text.
func readUntil(output io.Reader, text string) {
	for lines := bufio.NewScanner(output); lines.Scan() && !strings.Contains(lines.Text(), text); {
	}
}

func eventually(t *testing.T, what string, ended <-chan error, ok func() bool) {
	t.Helper()
	deadline := time.After(20 * time.Second)
	for !ok() {
		select {
		case err := <-ended:
			t.Fatalf("the Agent ended before %s: %v", what, err)
		case <-deadline:
			t.Fatalf("no %s within 20 s", what)
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// On a Mac the desktop app says so when it could not start the Agent under the
// Agent's own permissions, and only the log tells later which ones counted.
func TestAgentLogsThatItRunsUnderTheAppsPermissions(t *testing.T) {
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer relay.Close()
	for _, why := range []string{"", "not found"} {
		t.Setenv("REMOTEARC_APP_PERMISSIONS", why)
		home := t.TempDir()
		_, output, _ := startAgent(t, home, relay.URL, map[string]any{
			"deviceId": "device", "deviceToken": "token", "deviceName": "Mac", "origin": relay.URL,
			"mode": "managed", "backgroundEnabled": false,
		})
		readUntil(output, "Relay unavailable")
		log, err := os.ReadFile(filepath.Join(home, ".remotearc", "logs", "events.log"))
		if err != nil {
			t.Fatal(err)
		}
		if said := strings.Contains(string(log), "under its own macOS permissions (not found)"); said != (why != "") {
			t.Fatalf("with %q the log has:\n%s", why, log)
		}
	}
}

// The desktop app reads the Agent's output through a pipe, which breaks when
// the app quits. The Agent goes on working and keeps its log.
func TestAgentOutlivesTheAppThatStartedIt(t *testing.T) {
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable) // so it says, again and again, that it reconnects
	}))
	defer relay.Close()
	home := t.TempDir()
	agent, output, ended := startAgent(t, home, relay.URL, map[string]any{
		"deviceId": "device", "deviceToken": "token", "deviceName": "PC", "origin": relay.URL,
		"mode": "managed", "backgroundEnabled": false,
	})
	readUntil(output, "Relay unavailable")
	log := func() int {
		data, _ := os.ReadFile(filepath.Join(home, ".remotearc", "logs", "events.log"))
		return strings.Count(string(data), "Relay unavailable")
	}
	eventually(t, "a first line in its log", ended, func() bool { return log() > 0 })
	before := log()
	output.Close() // the app quits
	eventually(t, "two more lines in its log", ended, func() bool { return log() >= before+2 })

	// Opened again, the app finds this same Agent as it finds any that runs: the
	// local control channel (apps/desktop/src-tauri/src/agent.rs) answers.
	status, err := control.Request(context.Background(), filepath.Join(home, ".remotearc", "agent"), "GET", "/status")
	if err != nil {
		t.Fatalf("the app opened again finds no Agent: %v", err)
	}
	if pid, _ := status["pid"].(float64); int(pid) != agent.Process.Pid || status["engine"] != "go" {
		t.Fatalf("the app opened again finds another Agent: %v, started as %d", status, agent.Process.Pid)
	}
}

// A pairing code is of use only to the app that reads it: once that has quit,
// an Agent that is not paired yet ends instead of asking for codes nobody sees.
func TestUnpairedAgentEndsWithTheAppThatStartedIt(t *testing.T) {
	var codes atomic.Int32
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/device/start" {
			w.WriteHeader(http.StatusPreconditionRequired) // not approved yet
			return
		}
		codes.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{"device_code": "d", "device_secret": "s", "user_code": "ABCD-EFGH",
			"verification_uri": "https://remotearc.app/pair", "expires_in": 600, "interval": 2})
	}))
	defer relay.Close()
	_, output, ended := startAgent(t, t.TempDir(), relay.URL, nil)
	readUntil(output, "remotearc_pairing")
	output.Close()
	select {
	case <-ended:
	case <-time.After(20 * time.Second):
		t.Fatalf("still pairing 20 s after the app quit, %d codes", codes.Load())
	}
}

// The app can quit right after it approved the code. The computer is in the
// person's account by then, so the Agent collects its credential and goes on:
// without it the account would keep a computer that never comes online.
func TestApprovedAgentOutlivesTheAppThatApprovedIt(t *testing.T) {
	var approved atomic.Bool
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/device/start":
			_ = json.NewEncoder(w).Encode(map[string]any{"device_code": "d", "device_secret": "s", "user_code": "ABCD-EFGH",
				"verification_uri": "https://remotearc.app/pair", "expires_in": 600, "interval": 2})
		case r.URL.Path == "/api/device/token" && approved.Load():
			_ = json.NewEncoder(w).Encode(map[string]any{"device_id": "approved-device", "device_token": "token"})
		case r.URL.Path == "/api/device/token":
			w.WriteHeader(http.StatusPreconditionRequired)
		default:
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer relay.Close()
	home := t.TempDir()
	_, output, ended := startAgent(t, home, relay.URL, nil)
	readUntil(output, "remotearc_pairing")
	approved.Store(true)
	output.Close() // the app quits before the Agent asks again
	read := func(name ...string) string {
		data, _ := os.ReadFile(filepath.Join(append([]string{home, ".remotearc"}, name...)...))
		return string(data)
	}
	eventually(t, "it saved the approved pairing", ended, func() bool { return strings.Contains(read("config.json"), "approved-device") })
	eventually(t, "it went on working", ended, func() bool { return strings.Count(read("logs", "events.log"), "Relay unavailable") >= 2 })
}

// Started while another Agent works, it only shows that Agent's log. With its
// reader gone it ends, and the Agent it followed goes on.
func TestFollowerEndsWithTheAppThatStartedIt(t *testing.T) {
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer relay.Close()
	home := t.TempDir()
	saved := map[string]any{"deviceId": "device", "deviceToken": "token", "deviceName": "PC", "origin": relay.URL,
		"mode": "managed", "backgroundEnabled": false}
	_, output, working := startAgent(t, home, relay.URL, saved)
	readUntil(output, "Relay unavailable")
	go func() { _, _ = io.Copy(io.Discard, output) }()
	_, followed, follower := startAgent(t, home, relay.URL, nil)
	readUntil(followed, "Following its operation log")
	followed.Close()
	select {
	case <-follower:
	case err := <-working:
		t.Fatalf("the working Agent ended: %v", err)
	case <-time.After(20 * time.Second):
		t.Fatal("still following 20 s after its reader went")
	}
	select {
	case err := <-working:
		t.Fatalf("the working Agent ended with its follower: %v", err)
	case <-time.After(time.Second):
	}
}
