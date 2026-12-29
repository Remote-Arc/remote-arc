package codingagent

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// TestHelperSomeone stands in for a program that speaks the Agent Client Protocol,
// where a process is needed. A message tells it what to do.
func TestHelperSomeone(t *testing.T) {
	if os.Getenv("FAKE_SOMEONE") == "" {
		return
	}
	dir, _ := os.Getwd()
	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
		var line struct {
			ID     string
			Method string
			Params struct {
				Prompt []struct{ Text string }
			}
		}
		json.Unmarshal(in.Bytes(), &line)
		answer := func(result string) { fmt.Printf(`{"jsonrpc":"2.0","id":"%s",%s}`+"\n", line.ID, result) }
		switch line.Method {
		case "initialize":
			facts, _ := json.Marshal(map[string]any{"args": os.Args[len(os.Args)-1], "level": os.Getenv("SOMEONE_LEVEL"), "dir": filepath.Base(dir)})
			answer(`"result":{"protocolVersion":1,"agentInfo":` + string(facts) + `,"authMethods":[{"id":"login"}]}`)
		case "session/new":
			switch os.Getenv("SOMEONE_LEVEL") {
			case "signed-out":
				answer(`"error":{"code":-32000,"message":"Authentication required"}`)
			case "breaks":
				fmt.Fprintln(os.Stderr, "cannot read its settings")
				os.Exit(4)
			case "talks":
				fmt.Fprintf(os.Stderr, "cannot use %s\n", in.Text())
				os.Exit(4)
			case "hangs":
			default:
				answer(`"result":{"sessionId":"` + acpThread + `","models":["a/b"]}`)
			}
		case "session/prompt":
			fmt.Println(acpWrites("message", "You said "))
			fmt.Println(acpWrites("message", line.Params.Prompt[0].Text))
			switch line.Params.Prompt[0].Text {
			case "break":
				os.Exit(3)
			case "break in a line":
				fmt.Fprint(os.Stdout, acpWrites("message", "this is never whole")[:60])
				os.Exit(3)
			case "tell all":
				fmt.Println(acpUpdated(`{"sessionUpdate":"tool_call_update","toolCallId":"t1","rawOutput":"` + strings.Repeat("x", 5<<20) + `"}`))
			}
			answer(`"result":{"stopReason":"end_turn"}`)
		}
	}
	os.Exit(0)
}

func someone(name string, args ...string) *exec.Cmd {
	cmd := exec.Command(os.Args[0], append([]string{"-test.run=TestHelperSomeone", "--"}, args...)...)
	cmd.Env = append(os.Environ(), "FAKE_SOMEONE="+name)
	return cmd
}

func acpSessionArgs(root, level string) map[string]any {
	args := acpArgs(nil)
	args["tag"], args["cwd"], args["prompt"], args["message_id"] = draftRun, root, "hello", firstID
	args["run"].(map[string]any)["env"] = map[string]any{"SOMEONE_LEVEL": level}
	return args
}

func TestAProgramsSession(t *testing.T) {
	root := t.TempDir()
	m, p := New(), protocol.Policy{WorkspaceRoots: []string{root}}
	m.Command = someone
	started, err := m.Call("agent_session_start", acpSessionArgs(root, "high"), p)
	if err != nil {
		t.Fatal(err)
	}
	id := started.(map[string]any)["session"].(string)
	lines := events(t, m, func(lines []string, _ Event) bool { return contains(lines, "end_turn") })
	facts, _ := json.Marshal(map[string]any{"args": "acp", "level": "high", "dir": filepath.Base(root)})
	want := []string{`{"jsonrpc":"2.0","id":"ra:initialize","result":{"protocolVersion":1,"agentInfo":` + string(facts) + `,"authMethods":[{"id":"login"}]}}`,
		`{"jsonrpc":"2.0","id":"ra:open","result":{"sessionId":"` + acpThread + `","models":["a/b"]}}`,
		relayTaken(firstID, "next"), acpWrites("message", "You said hello"), acpDone(1, "end_turn")}
	if !sameLines(lines, want) {
		t.Fatalf("the Relay was told\n%s\nwant\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}
	// What it wrote before it broke is not lost.
	if _, err := m.Call("agent_session_input", map[string]any{"session": id, "message": "break", "message_id": blueID}, p); err != nil {
		t.Fatal(err)
	}
	var code int
	lines = events(t, m, func(_ []string, e Event) bool {
		if e.Exited {
			code = *e.ExitCode
		}
		return e.Exited
	})
	if !sameLines(lines, []string{relayTaken(blueID, "next"), acpWrites("message", "You said break")}) || code != 3 {
		t.Fatalf("it ended with %d, and the Relay was told %q", code, lines)
	}
}

func TestAProgramThatDoesNotOpen(t *testing.T) {
	root := t.TempDir()
	m, p := New(), protocol.Policy{WorkspaceRoots: []string{root}}
	m.Command = someone
	for level, want := range map[string]string{
		"signed-out": `{"step":"open","method":"session/new","code":-32000,"message":"Authentication required","auth_methods":[{"id":"login"}]`,
		"breaks":     `{"step":"open","method":"session/new","message":"it ended with 4. cannot read its settings\n","auth_methods":[{"id":"login"}],"exit_code":4,"stderr":"cannot read its settings\n"}`,
		"hangs":      `{"step":"open","method":"session/new","message":"it did not answer","auth_methods":[{"id":"login"}]`,
	} {
		args := acpSessionArgs(root, level)
		if level == "hangs" {
			args["acp"].(map[string]any)["within_ms"] = 3000.0
		}
		if _, err := m.Call("agent_session_start", args, p); err == nil || !strings.HasPrefix(err.Error(), "AGENT_SESSION_ACP: "+want) {
			t.Errorf("%s: %v", level, err)
		}
	}
	m.Command = func(string, ...string) *exec.Cmd { return exec.Command(filepath.Join(root, "not-there")) }
	if _, err := m.Call("agent_session_start", acpSessionArgs(root, ""), p); err == nil || !strings.HasPrefix(err.Error(), `AGENT_SESSION_ACP: {"step":"find"`) {
		t.Errorf("not installed: %v", err)
	}
	if _, err := m.Call("agent_session_start", acpSessionArgs(t.TempDir(), ""), p); err == nil || strings.Contains(err.Error(), "AGENT_SESSION_ACP") {
		t.Errorf("in a folder that is not trusted: %v", err)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.sessions) != 0 || m.starting != 0 || len(m.events) != 0 {
		t.Fatalf("%d sessions, %d places and %d events are left of those that never opened", len(m.sessions), m.starting, len(m.events))
	}
}

// A look brings back what the program says of itself and leaves nothing behind.
func TestALookAtAProgram(t *testing.T) {
	root := t.TempDir()
	m, p := New(), protocol.Policy{WorkspaceRoots: []string{root}}
	m.Command = someone
	ended := make(chan int, 1)
	m.Hold = func(_ string, pid int) func() { return func() { ended <- pid } }
	args := acpArgs(nil)
	args["cwd"], args["look"] = root, true
	looked, err := m.Call("agent_session_start", args, p)
	if err != nil {
		t.Fatal(err)
	}
	said, _ := json.Marshal(looked)
	if !strings.Contains(string(said), `"ra:open":{"sessionId":"`+acpThread+`","models":["a/b"]}`) || !strings.Contains(string(said), `"ra:initialize":{"protocolVersion":1`) {
		t.Fatalf("the look says %s", said)
	}
	<-ended // its process is gone
	args["run"].(map[string]any)["env"] = map[string]any{"SOMEONE_LEVEL": "signed-out"}
	if _, err := m.Call("agent_session_start", args, p); err == nil || !strings.Contains(err.Error(), "-32000") {
		t.Fatalf("signed out: %v", err)
	}
	<-ended
	args["cwd"] = t.TempDir()
	if _, err := m.Call("agent_session_start", args, p); err == nil {
		t.Fatal("it looked in a folder that is not trusted")
	}
	if len(m.sessions) != 0 || len(m.events) != 0 || len(m.looks) != 0 {
		t.Fatalf("%d sessions, %d events and %d looks are left", len(m.sessions), len(m.events), len(m.looks))
	}
}

// The Relay names the folder an installer uses, so that a new program is found.
func TestAProgramIsFoundWhereTheRelaySays(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	name := "someone-new"
	file := filepath.Join(home, ".someone", "bin", name)
	if runtime.GOOS == "windows" {
		file += ".exe"
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	args := acpArgs(nil)
	run := args["run"].(map[string]any)
	run["program"] = name
	if _, err := New().acpStart(args, home, protocol.Policy{}); err == nil {
		t.Fatal("it was found without being told where")
	}
	run["look_in"] = []any{"~/.nobody/bin", "~/.someone/bin"}
	start, err := New().acpStart(args, home, protocol.Policy{})
	if err != nil {
		t.Fatal(err)
	}
	if start.cmd.Path != file {
		t.Fatalf("it starts %q", start.cmd.Path)
	}
	path := ""
	for _, item := range start.cmd.Env {
		if strings.HasPrefix(item, "PATH=") {
			path = item
		}
	}
	if !strings.Contains(path, filepath.Dir(file)) {
		t.Fatal("its own folder is not on its PATH")
	}
}

// What a program prints is not always whole, nor short.
func TestAProgramThatPrintsWhatItLikes(t *testing.T) {
	root := t.TempDir()
	m, p := New(), protocol.Policy{WorkspaceRoots: []string{root}}
	m.Command = someone
	args := acpSessionArgs(root, "")
	args["prompt"] = "tell all"
	started, err := m.Call("agent_session_start", args, p)
	if err != nil {
		t.Fatal(err)
	}
	lines := events(t, m, func(lines []string, _ Event) bool { return contains(lines, "end_turn") })
	long := lines[len(lines)-2]
	if !strings.Contains(long, fmt.Sprintf(`[%d more bytes]"`, 5<<20-acpLongest)) || len(long) > acpLongest+500 {
		t.Fatalf("a line of 5 MB is passed on with %d bytes: …%s", len(long), long[max(0, len(long)-80):])
	}
	id := started.(map[string]any)["session"]
	if _, err := m.Call("agent_session_input", map[string]any{"session": id, "message": "break in a line", "message_id": blueID}, p); err != nil {
		t.Fatal(err)
	}
	lines = events(t, m, func(_ []string, e Event) bool { return e.Exited })
	if want := []string{relayTaken(blueID, "next"), acpWrites("message", "You said break in a line")}; !sameLines(lines, want) {
		t.Fatalf("the Relay was told %q", lines)
	}
}

// A program that cannot start may print all that it was given, with the Relay's keys.
func TestAKeyDoesNotComeBackInAnError(t *testing.T) {
	root := t.TempDir()
	m, p := New(), protocol.Policy{WorkspaceRoots: []string{root}}
	m.Command = someone
	args := acpSessionArgs(root, "talks")
	args["servers"] = []any{map[string]any{"name": agentsServerName, "url": "https://relay.example/mcp/agents", "token": testAgentsToken, "allow": []any{}}}
	_, err := m.Call("agent_session_start", args, p)
	if err == nil || !strings.Contains(err.Error(), "Bearer [key]") || strings.Contains(err.Error(), testAgentsToken) {
		t.Fatalf("the Relay was told %v", err)
	}
}
