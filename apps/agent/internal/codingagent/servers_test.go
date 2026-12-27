package codingagent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

var testAgentsToken = "rata.eyJyIjoiYXJfMDEyMzQ1Njc4OWFiIn0." + strings.Repeat("B", 43)

// startedWith opens a session with these arguments besides the usual ones and
// returns it with what Claude Code was started with.
func startedWith(t *testing.T, extra map[string]any) (session string, argv []string) {
	t.Helper()
	root := t.TempDir()
	m := fake(t)
	p := protocol.Policy{WorkspaceRoots: []string{root}}
	args := map[string]any{"agent": "claude", "tag": "ar_0123456789ab", "session_ref": ref,
		"mode": "acceptEdits", "cwd": root, "prompt": "hello"}
	for key, value := range extra {
		args[key] = value
	}
	started, err := m.Call("agent_session_start", args, p)
	if err != nil {
		t.Fatal(err)
	}
	session = started.(map[string]any)["session"].(string)
	// Stop it and wait, so Windows can remove the folder it ran in.
	t.Cleanup(func() {
		m.Call("agent_session_stop", map[string]any{"session": session}, p)
		events(t, m, func(_ []string, e Event) bool { return e.Exited })
	})
	lines := events(t, m, func(l []string, _ Event) bool { return contains(l, `"args"`) })
	var init struct{ Args []string }
	if err := json.Unmarshal([]byte(lines[0]), &init); err != nil {
		t.Fatal(err)
	}
	return session, init.Args
}

// after is the argument that follows a flag; ok is false without the flag.
func after(argv []string, flag string) (value string, ok bool) {
	i := slices.Index(argv, flag)
	if i < 0 || i+1 >= len(argv) {
		return "", i >= 0
	}
	return argv[i+1], true
}

type permissions struct{ Allow, Deny []string }

func permissionsOf(t *testing.T, argv []string) permissions {
	t.Helper()
	raw, _ := after(argv, "--settings")
	var settings struct{ Permissions permissions }
	if err := json.Unmarshal([]byte(raw), &settings); err != nil {
		t.Fatalf("settings %q: %v", raw, err)
	}
	return settings.Permissions
}

func serversIn(t *testing.T, file string) map[string]string {
	t.Helper()
	body, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		McpServers map[string]struct {
			Type, URL  string
			Headers    map[string]string
			AlwaysLoad bool
		}
	}
	if err := json.Unmarshal(body, &config); err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for name, server := range config.McpServers {
		out[name] = server.Type + " " + server.URL + " " + server.Headers["Authorization"]
		if server.AlwaysLoad {
			out[name] = "always " + out[name]
		}
	}
	return out
}

// A session gets the Relay's server for the other agents from its private file,
// beside its own tools and servers, and asks about every tool that is not named.
func TestASessionGetsTheRelaysServerForOtherAgents(t *testing.T) {
	home := t.TempDir()
	t.Setenv("REMOTEARC_HOME", home)
	session, argv := startedWith(t, map[string]any{
		"servers": []any{map[string]any{"name": "remote_arc_agents", "url": "https://relay.example/mcp/agents", "token": testAgentsToken, "allow": []any{"status"}}},
	})
	if got := permissionsOf(t, argv); !slices.Equal(got.Allow, []string{"mcp__remote_arc_agents__status"}) {
		t.Fatalf("permissions %+v", got)
	}
	if strings.Contains(strings.Join(argv, " "), testAgentsToken) {
		t.Fatal("the token is on the command line")
	}
	file, _ := after(argv, "--mcp-config")
	if want := filepath.Join(home, ".remotearc", "agent-desktop", session+".json"); file != want {
		t.Fatalf("configuration at %q, want %q", file, want)
	}
	got := serversIn(t, file)
	if len(got) != 1 || got["remote_arc_agents"] != "always http https://relay.example/mcp/agents Bearer "+testAgentsToken {
		t.Fatalf("servers %v", got)
	}
}

// Both of the Relay's servers come from one file, each with its own rules.
func TestASessionGetsBothOfTheRelaysServers(t *testing.T) {
	home := t.TempDir()
	t.Setenv("REMOTEARC_HOME", home)
	_, argv := startedWith(t, map[string]any{
		"allow":   []any{"Bash(npm test)"},
		"desktop": map[string]any{"url": "https://relay.example/mcp/agent-desktop", "token": testDesktopToken},
		"servers": []any{map[string]any{"name": "remote_arc_agents", "url": "https://relay.example/mcp/agents", "token": testAgentsToken,
			"allow": []any{"message_starter", "read_messages"}}},
	})
	if got := permissionsOf(t, argv); !slices.Equal(got.Allow, []string{
		"Bash(npm test)", "mcp__remote_arc_desktop__desktop_snapshot",
		"mcp__remote_arc_agents__message_starter", "mcp__remote_arc_agents__read_messages"}) {
		t.Fatalf("permissions %+v", got)
	}
	file, _ := after(argv, "--mcp-config")
	got := serversIn(t, file)
	if len(got) != 2 || !strings.HasSuffix(got["remote_arc_desktop"], testDesktopToken) || !strings.HasSuffix(got["remote_arc_agents"], testAgentsToken) {
		t.Fatalf("servers %v", got)
	}
	// Claude sees how to start and write to others from its first message on; the
	// screen's tools wait until it searches for them, as before.
	if !strings.HasPrefix(got["remote_arc_agents"], "always ") || strings.HasPrefix(got["remote_arc_desktop"], "always ") {
		t.Fatalf("servers %v", got)
	}
}

// The Agent hands a token to the Relay's own address only, and starts nothing
// when it does not know what it was asked for.
func TestSessionStartRefusesServersItDoesNotKnow(t *testing.T) {
	home := t.TempDir()
	t.Setenv("REMOTEARC_HOME", home)
	root := t.TempDir()
	m := fake(t)
	good := func() map[string]any {
		return map[string]any{"name": "remote_arc_agents", "url": "https://relay.example/mcp/agents", "token": testAgentsToken, "allow": []any{"status"}}
	}
	with := func(key string, value any) []any { server := good(); server[key] = value; return []any{server} }
	for name, extra := range map[string]map[string]any{
		"another name":            {"servers": with("name", "github")},
		"the desktop's name":      {"servers": with("name", "remote_arc_desktop")},
		"plain http":              {"servers": with("url", "http://relay.example/mcp/agents")},
		"another path":            {"servers": with("url", "https://relay.example/mcp")},
		"a query":                 {"servers": with("url", "https://relay.example/mcp/agents?x=1")},
		"another server's token":  {"servers": with("token", testDesktopToken)},
		"a token with a flag":     {"servers": with("token", testAgentsToken+"\n--x")},
		"no word on what it may":  {"servers": with("allow", nil)},
		"a rule for every tool":   {"servers": with("allow", "all")},
		"a rule for a tool":       {"servers": with("allow", []any{"status", "*"})},
		"the same server twice":   {"servers": []any{good(), good()}},
		"servers not in a list":   {"servers": good()},
		"a server that is a word": {"servers": []any{"remote_arc_agents"}},
	} {
		args := map[string]any{"agent": "claude", "tag": "ar_0123456789ab", "session_ref": ref, "mode": "acceptEdits", "cwd": root, "prompt": "hello"}
		for key, value := range extra {
			args[key] = value
		}
		if _, err := m.Call("agent_session_start", args, protocol.Policy{WorkspaceRoots: []string{root}}); err == nil {
			t.Errorf("%s was accepted", name)
		} else if strings.Contains(err.Error(), testAgentsToken) {
			t.Errorf("%s: the error tells the token: %v", name, err)
		}
	}
	if m.openLocked() != 0 {
		t.Fatal("a refused call started a session")
	}
	if names := desktopFiles(t, home); len(names) != 0 {
		t.Fatalf("files from refused calls: %v", names)
	}
}
