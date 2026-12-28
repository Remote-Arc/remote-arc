package codingagent

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// TestHelperCodex stands in for `codex app-server` where a process is needed.
func TestHelperCodex(t *testing.T) {
	how := os.Getenv("FAKE_CODEX")
	if how == "" {
		return
	}
	if how == "too old" {
		fmt.Fprintln(os.Stderr, "error: unrecognized subcommand 'app-server'")
		os.Exit(2)
	}
	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
		var line struct {
			ID     int
			Method string
			Params struct {
				ThreadID string `json:"threadId"`
				Client   string `json:"clientUserMessageId"`
			}
		}
		json.Unmarshal(in.Bytes(), &line)
		say := func(lines ...string) {
			fmt.Println(strings.ReplaceAll(strings.Join(lines, "\n"), `"#"`, `"threadId":"`+codexThread+`"`))
		}
		switch line.Method {
		case "initialize":
			say(`{"id":1,"result":{"userAgent":"remote_arc/0.180.0 (Ubuntu)"}}`)
		case "thread/resume":
			say(`{"id":2,"error":{"code":-32600,"message":"no rollout found for thread id ` + line.Params.ThreadID + `"}}`)
		case "thread/start":
			say(`{"id":2,"result":{"thread":{"id":"` + codexThread + `"}}}`)
		case "turn/start":
			home, _ := json.Marshal("home " + os.Getenv("CODEX_HOME") + " args " + strings.Join(os.Args[2:], " "))
			say(codexBegins("t1"), codexRepeats("u1", `"`+line.Params.Client+`"`, "x"),
				`{"method":"item/completed","params":{"item":{"type":"agentMessage","id":"m1","text":`+string(home)+`},"#"}}`, codexUsage, codexEnds("t1", "completed", ""))
		}
	}
	os.Exit(0)
}

func TestACodexSession(t *testing.T) {
	home, root := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	m, how := New(), "works"
	m.Command = func(name string, args ...string) *exec.Cmd {
		if base := strings.TrimSuffix(filepath.Base(name), filepath.Ext(name)); base != "codex" {
			t.Fatalf("started %q", name)
		}
		cmd := exec.Command(os.Args[0], append([]string{"-test.run=TestHelperCodex", "--"}, args...)...)
		cmd.Env = append(os.Environ(), "FAKE_CODEX="+how)
		return cmd
	}
	p := protocol.Policy{WorkspaceRoots: []string{root}}
	args := map[string]any{"agent": "codex", "tag": "ar_0123456789ab", "mode": "workspace-write", "cwd": root, "prompt": "hello", "message_id": firstID, "account": "work"}
	started, err := m.Call("agent_session_start", args, p)
	if err != nil {
		t.Fatal(err)
	}
	id := started.(map[string]any)["session"].(string)
	lines := events(t, m, func(lines []string, _ Event) bool { return contains(lines, "turn.completed") })
	said, _ := json.Marshal("home " + filepath.Join(home, ".remote-arc", "accounts", "codex", "work") + " args -- app-server")
	want := []string{`{"type":"thread.started","thread_id":"` + codexThread + `"}`, relayTaken(firstID, "next"),
		`{"type":"item.completed","item":{"id":"m1","type":"agent_message","text":` + string(said) + `}}`, relayDone}
	if !sameLines(lines, want) {
		t.Fatalf("the Relay was told %q, want %q", lines, want)
	}
	if _, err := m.Call("agent_session_stop", map[string]any{"session": id}, p); err != nil {
		t.Fatal(err)
	}
	events(t, m, func(_ []string, e Event) bool { return e.Exited })

	// Where it cannot open, the call says so and nothing else is heard of it:
	// the Relay then runs the turn with `codex exec`.
	args["session_ref"], args["resume"] = ref, true
	for reason, kind := range map[string]string{"no rollout found for thread id " + ref: "works", "unrecognized subcommand": "too old"} {
		how = kind
		if _, err := m.Call("agent_session_start", args, p); err == nil || !strings.HasPrefix(err.Error(), "AGENT_SESSION_UNAVAILABLE: ") || !strings.Contains(err.Error(), reason) {
			t.Fatalf("%s: %v", kind, err)
		}
	}
	m.mu.Lock()
	left := len(m.sessions) - 1 // the first one can still be read
	m.mu.Unlock()
	select {
	case e := <-m.Events():
		t.Fatalf("the Relay heard of a session that never opened: %+v", e)
	default:
	}
	if left != 0 || m.starting != 0 {
		t.Fatalf("%d sessions and %d places are kept for those that never opened", left, m.starting)
	}
	m.Command = func(string, ...string) *exec.Cmd { return exec.Command(root + "/no-such-codex") }
	if _, err := m.Call("agent_session_start", args, p); err == nil || !strings.HasPrefix(err.Error(), "Codex did not start: ") {
		t.Fatalf("missing Codex: %v", err)
	}
}

// One that is gone before it could be spoken to is told by its own last words,
// not by nobody having listened.
func TestAnAgentThatTookNoMessageSaysWhy(t *testing.T) {
	m, unsaid := New(), errors.New("write |1: broken pipe")
	s := &session{id: "as_1", opening: true, cmd: &exec.Cmd{}, gone: make(chan struct{})}
	m.sessions[s.id] = s
	time.AfterFunc(20*time.Millisecond, func() {
		s.mu.Lock()
		s.exited, s.exitCode, s.stderr = true, 127, "env: node: No such file or directory"
		s.mu.Unlock()
		close(s.gone)
	})
	err := m.opened(s, make(chan error), unsaid)
	if err == nil || !strings.HasPrefix(err.Error(), "AGENT_SESSION_UNAVAILABLE: ") || !strings.HasSuffix(err.Error(), "it ended with 127. env: node: No such file or directory") {
		t.Fatal(err)
	}
	if len(m.sessions) != 0 {
		t.Fatal("the session is kept")
	}
}

// What a session said while it opened, its end too, reaches the Relay once the
// call that opened it has succeeded.
func TestASessionIsHeardOfOnceItIsOpen(t *testing.T) {
	m, opened := New(), make(chan error, 1)
	s := &session{id: "as_1", opening: true, lines: []string{"one"}, gone: make(chan struct{})}
	m.flush(s, false)
	s.exited, s.told, s.exitCode = true, true, 3
	m.flush(s, true)
	if len(m.events) != 0 {
		t.Fatal("the Relay heard of it too early")
	}
	opened <- nil
	if err := m.opened(s, opened, nil); err != nil {
		t.Fatal(err)
	}
	if e := <-m.Events(); !e.Exited || *e.ExitCode != 3 || len(e.Lines) != 1 {
		t.Fatalf("the Relay heard %+v", e)
	}
}

// A session can end without another line, as when nobody used it for long. The Relay
// takes a list, and dropped such an end while it said null.
func TestTheEndOfASessionThatSaidNothingMoreIsHeard(t *testing.T) {
	m := &Manager{Now: time.Now, events: make(chan Event, 1)}
	m.flush(&session{id: "as_1", exited: true, told: true}, true)
	if said, err := json.Marshal(<-m.Events()); err != nil || !strings.Contains(string(said), `"lines":[]`) {
		t.Fatalf("the Relay heard %s (%v)", said, err)
	}
}
