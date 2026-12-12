package codingagent

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/policy"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

var testDesktopToken = "radt.eyJyIjoiYXJfMDEyMzQ1Njc4OWFiIn0." + strings.Repeat("A", 43)

func desktopFiles(t *testing.T, home string) []string {
	t.Helper()
	entries, _ := os.ReadDir(filepath.Join(home, ".remotearc", "agent-desktop"))
	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

// A session the Relay offers the desktop to gets the Relay's desktop server
// from a file only this user can read, may look at the screen without asking,
// and the file is gone once the session ends.
func TestSessionGetsTheRelayDesktopServerFromAPrivateFile(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	t.Setenv("REMOTEARC_HOME", home)
	m := fake(t)
	p := protocol.Policy{WorkspaceRoots: []string{root}}
	started, err := m.Call("agent_session_start", map[string]any{
		"agent": "claude", "tag": "ar_0123456789ab", "session_ref": ref, "mode": "acceptEdits",
		"cwd": root, "prompt": "hello", "allow": []any{"Bash(npm test)"},
		"desktop": map[string]any{"url": "https://relay.example/mcp/agent-desktop", "token": testDesktopToken},
	}, p)
	if err != nil {
		t.Fatal(err)
	}
	session := started.(map[string]any)["session"].(string)
	lines := events(t, m, func(l []string, _ Event) bool { return contains(l, `"args"`) })
	var init map[string]any
	json.Unmarshal([]byte(lines[0]), &init)
	args := fmt.Sprint(init["args"])
	file := filepath.Join(home, ".remotearc", "agent-desktop", session+".json")
	if !strings.Contains(args, "--mcp-config "+file) {
		t.Fatalf("arguments %s lack the MCP configuration %s", args, file)
	}
	if !strings.Contains(args, `"allow":["Bash(npm test)","mcp__remote_arc_desktop__desktop_snapshot"]`) {
		t.Fatalf("arguments %s do not let Claude Code look at the screen", args)
	}
	if strings.Contains(args, testDesktopToken) || strings.Contains(args, "desktop_act") {
		t.Fatalf("the token or a rule to act reached the command line: %s", args)
	}
	body, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		McpServers map[string]struct {
			Type    string            `json:"type"`
			URL     string            `json:"url"`
			Headers map[string]string `json:"headers"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal(body, &config); err != nil {
		t.Fatal(err)
	}
	server := config.McpServers["remote_arc_desktop"]
	if server.Type != "http" || server.URL != "https://relay.example/mcp/agent-desktop" || server.Headers["Authorization"] != "Bearer "+testDesktopToken {
		t.Fatalf("configuration %s", body)
	}
	if info, _ := os.Stat(file); runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("configuration readable by others: %v", info.Mode())
	}
	// The file sits in the Agent's own data folder, out of the file tools' reach.
	if _, err := policy.Enforce(file, protocol.Policy{}, false); err == nil {
		t.Fatalf("file tools can read the desktop token in %s", file)
	}
	m.Call("agent_session_stop", map[string]any{"session": session}, p)
	events(t, m, func(_ []string, e Event) bool { return e.Exited })
	if names := desktopFiles(t, home); len(names) != 0 {
		t.Fatalf("left behind after the session: %v", names)
	}
}

// Without an offer nothing changes: no MCP configuration, no extra rule.
func TestSessionWithoutADesktopOfferAddsNoServer(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	t.Setenv("REMOTEARC_HOME", home)
	m := fake(t)
	p := protocol.Policy{WorkspaceRoots: []string{root}}
	started, err := m.Call("agent_session_start", map[string]any{
		"agent": "claude", "tag": "ar_0123456789ab", "session_ref": ref, "mode": "acceptEdits",
		"cwd": root, "prompt": "hello",
	}, p)
	if err != nil {
		t.Fatal(err)
	}
	lines := events(t, m, func(l []string, _ Event) bool { return contains(l, `"args"`) })
	if contains(lines[:1], "--mcp-config") || contains(lines[:1], "remote_arc_desktop") {
		t.Fatalf("a desktop server without an offer: %s", lines[0])
	}
	m.Call("agent_session_stop", map[string]any{"session": started.(map[string]any)["session"]}, p)
	events(t, m, func(_ []string, e Event) bool { return e.Exited })
	if names := desktopFiles(t, home); len(names) != 0 {
		t.Fatalf("files without an offer: %v", names)
	}
}

// An offer that is not the Relay's desktop server over https, or a token that
// is not one, starts nothing and writes nothing.
func TestSessionStartRefusesABadDesktopOffer(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	t.Setenv("REMOTEARC_HOME", home)
	m := fake(t)
	p := protocol.Policy{WorkspaceRoots: []string{root}}
	for _, offer := range []map[string]any{
		{"url": "http://relay.example/mcp/agent-desktop", "token": testDesktopToken},
		{"url": "https://relay.example/mcp", "token": testDesktopToken},
		{"url": "https://relay.example/mcp/agent-desktop?x=1", "token": testDesktopToken},
		{"url": "https://user:pw@relay.example/mcp/agent-desktop", "token": testDesktopToken},
		{"url": "file:///mcp/agent-desktop", "token": testDesktopToken},
		{"url": "https://relay.example/mcp/agent-desktop", "token": "secret"},
		{"url": "https://relay.example/mcp/agent-desktop", "token": testDesktopToken + "\n--x"},
		{"url": "https://relay.example/mcp/agent-desktop"},
	} {
		_, err := m.Call("agent_session_start", map[string]any{
			"agent": "claude", "tag": "ar_0123456789ab", "session_ref": ref, "mode": "acceptEdits",
			"cwd": root, "prompt": "hello", "desktop": offer,
		}, p)
		if err == nil || !strings.Contains(err.Error(), "desktop server") {
			t.Fatalf("offer %v: %v", offer, err)
		}
	}
	if names := desktopFiles(t, home); len(names) != 0 {
		t.Fatalf("files from refused offers: %v", names)
	}
	if m.running() != 0 {
		t.Fatalf("a refused offer started a session")
	}
	// A test Relay on this computer may use plain http.
	if _, err := desktopServerFor(map[string]any{"desktop": map[string]any{"url": "http://127.0.0.1:8787/mcp/agent-desktop", "token": testDesktopToken}}, "as_test"); err != nil {
		t.Fatal(err)
	}
}

// Files older than any token in them are removed; newer ones are kept.
func TestSweepRemovesOnlyExpiredDesktopFiles(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	for name, age := range map[string]time.Duration{"old.json": desktopFileAge + time.Hour, "new.json": time.Hour, "other.txt": desktopFileAge + time.Hour} {
		file := filepath.Join(dir, name)
		os.WriteFile(file, []byte("{}"), 0o600)
		os.Chtimes(file, now.Add(-age), now.Add(-age))
	}
	sweepDesktopFiles(dir, now)
	entries, _ := os.ReadDir(dir)
	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	if strings.Join(names, ",") != "new.json,other.txt" {
		t.Fatalf("after the sweep: %v", names)
	}
}

// Session files an earlier release left in ~/agent-desktop, outside the
// Agent's data folder, are removed with the folder once it is empty; files
// the Agent did not write stay.
func TestEarlierDesktopFilesLeaveTheHomeFolder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("REMOTEARC_HOME", home)
	legacy := filepath.Join(home, "agent-desktop")
	os.MkdirAll(legacy, 0o700)
	old := filepath.Join(legacy, "as_0123456789abcdef.json")
	mine := filepath.Join(legacy, "notes.json")
	os.WriteFile(old, []byte("{}"), 0o600)
	os.WriteFile(mine, []byte("{}"), 0o600)
	offer := map[string]any{"desktop": map[string]any{"url": "https://relay.example/mcp/agent-desktop", "token": testDesktopToken}}
	desk, err := desktopServerFor(offer, "as_00000000000000aa")
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(home, ".remotearc", "agent-desktop", "as_00000000000000aa.json"); desk.file != want {
		t.Fatalf("configuration at %s, want %s", desk.file, want)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("an earlier session file is still in the home folder: %v", err)
	}
	if _, err := os.Stat(mine); err != nil {
		t.Fatalf("a file the Agent did not write was removed: %v", err)
	}
	os.Remove(mine)
	os.WriteFile(old, []byte("{}"), 0o600)
	if _, err := desktopServerFor(offer, "as_00000000000000bb"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatalf("the emptied folder stays in the home folder: %v", err)
	}
}
