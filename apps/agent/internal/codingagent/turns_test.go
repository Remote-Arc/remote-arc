package codingagent

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// lineTalk is a Claude Code session fed line by line, so a test decides what
// lies between two of them.
type lineTalk struct {
	t *testing.T
	m *Manager
	s *session
}

func newLineTalk(t *testing.T) *lineTalk {
	m := New()
	m.pace = time.Hour // only pushed() sends: no timer of its own on a slow machine
	s := &session{id: "as_1", tag: "ar_0123456789ab", stdin: &written{}, gone: make(chan struct{}), pushedAt: time.Now()}
	s.speaker = &claudeCode{a: &s.activity, id: s.id}
	m.sessions[s.id] = s
	return &lineTalk{t, m, s}
}

func (l *lineTalk) hears(lines ...string) {
	l.m.readOut(l.s, strings.NewReader(strings.Join(lines, "\n")+"\n"))
}

func (l *lineTalk) say(turn int, id, text string) error {
	_, err := l.m.input(map[string]any{"session": l.s.id, "message": text, "message_id": id, "turn": float64(turn)})
	return err
}

func (l *lineTalk) accepts(turn int, id, text string) {
	l.t.Helper()
	if err := l.say(turn, id, text); err != nil {
		l.t.Fatalf("%s for turn %d: %v", text, turn, err)
	}
}

func (l *lineTalk) refuses(turn int, id string) {
	l.t.Helper()
	if err := l.say(turn, id, "late"); err == nil || !strings.HasPrefix(err.Error(), "AGENT_TURN_OVER") {
		l.t.Fatalf("a message for turn %d: %v", turn, err)
	}
}

// pushed is what the Relay is sent now: how many lines, and what was not read.
func (l *lineTalk) pushed(lines int, unread ...string) {
	l.t.Helper()
	l.m.flush(l.s, false)
	e := <-l.m.Events()
	if len(e.Lines) != lines || !slices.Equal(e.Unread, unread) {
		l.t.Fatalf("pushed %d lines with %q unread, want %d with %q: %q", len(e.Lines), e.Unread, lines, unread, e.Lines)
	}
	read, err := l.m.read(map[string]any{"session": l.s.id})
	if err != nil || !slices.Equal(read.(map[string]any)["unread"].([]string), append([]string{}, unread...)) {
		l.t.Fatalf("read: %v %v", read, err)
	}
}

func lifecycle(id, state string) string {
	return `{"type":"command_lifecycle","command_uuid":"` + id + `","state":"` + state + `"}`
}

const lastID = "0d5a6f2e-4444-4a5b-8c6d-000000000004"

// A message for a turn that is over may have been given to the next one by
// then. Taking it would have it read twice.
func TestAMessageForATurnThatIsOverIsRefused(t *testing.T) {
	l := newLineTalk(t)
	l.accepts(3, firstID, "hello")
	l.hears(lifecycle(firstID, "queued"), lifecycle(firstID, "started"), lineInit)
	l.refuses(2, blueID)
	l.accepts(3, blueID, "blue")
	l.accepts(3, blueID, "blue") // sent again
	l.hears(lifecycle(blueID, "started"), lineReply, lineResult)
	l.accepts(3, blueID, "blue") // it was read: the same answer, whatever has happened since
	l.refuses(3, greenID)
	l.accepts(4, greenID, "green")
	l.refuses(3, lastID)
	l.accepts(3, blueID, "blue")

	// One that came just before the result keeps the turn open: it goes on.
	l.hears(lifecycle(greenID, "started"), lineInit)
	l.accepts(4, lastID, "last")
	l.hears(lineResult)
	other := strings.Replace(lastID, "4444", "5555", 1)
	l.accepts(4, other, "one more")
	l.hears(lifecycle(lastID, "started"), lifecycle(other, "started"), lineInit, lineResult)
	l.refuses(4, strings.Replace(lastID, "4444", "6666", 1))

	// A Relay that names no turn is not refused.
	if _, err := l.m.input(map[string]any{"session": l.s.id, "message": "x", "message_id": strings.Replace(lastID, "4444", "7777", 1)}); err != nil {
		t.Fatal(err)
	}
	for name, args := range map[string]map[string]any{
		"zero":       {"turn": float64(0), "message_id": lastID},
		"a fraction": {"turn": 1.5, "message_id": lastID},
		"below zero": {"turn": float64(-1), "message_id": lastID},
		"no id":      {"turn": float64(9)},
	} {
		args["session"], args["message"] = l.s.id, "x"
		if _, err := l.m.input(args); err == nil || !strings.Contains(err.Error(), "turn must be") {
			t.Errorf("a turn that is %s: %v", name, err)
		}
	}
}

// The Relay decides by these whether a result ends the turn, so they belong to
// the very lines they come with.
func TestThePushSaysWhatWasNotRead(t *testing.T) {
	l := newLineTalk(t)
	l.accepts(1, firstID, "hello")
	l.hears(lineRunning, lifecycle(firstID, "queued"), lineNoTasks)
	l.pushed(1, firstID)
	l.hears(lifecycle(firstID, "started"), lineInit)
	l.pushed(2)
	l.accepts(1, blueID, "blue")
	l.accepts(1, greenID, "green")
	l.hears(lifecycle(blueID, "started"), lineReply)
	l.pushed(2, greenID)
	l.hears(lineResult) // the end, or so it seems
	l.pushed(1, greenID)
	l.hears(lifecycle(greenID, "started"), lineInit, lineResult)
	l.pushed(3)

	// A Claude Code that does not say what it reads: what is held here counts.
	l = newLineTalk(t)
	l.accepts(1, firstID, "hello")
	l.hears(lineInit)
	l.accepts(1, blueID, "blue")
	l.hears(lineReply)
	l.pushed(3, blueID)
	l.hears(lineResult)
	l.pushed(1, blueID)
	l.hears(lineInit, lineResult)
	l.pushed(3)
	l.refuses(1, greenID)
}

func TestCodexsPushSaysWhatWasNotRead(t *testing.T) {
	c := newCodexTalk(t, "0.150.0", nil).open()
	unread := func(want ...string) {
		t.Helper()
		if got := c.s.activity.unread(); !slices.Equal(got, want) {
			t.Fatalf("%q unread, want %q", got, want)
		}
	}
	say := func(turn int, id string) error {
		_, err := c.m.say(c.s, incoming{id: id, text: "x", turn: turn})
		return err
	}
	if err := say(1, firstID); err != nil {
		t.Fatal(err)
	}
	unread(firstID)
	c.hears(codexBegins("t1"), codexRepeats("u1", "null", "x"))
	if err := say(1, blueID); err != nil {
		t.Fatal(err)
	}
	c.hears(codexSays("one"), codexRepeats("u2", "null", "x"), codexEnds("t1", "completed", ""))
	unread(blueID) // noted down only, so the turn goes on
	if err := say(1, greenID); err != nil {
		t.Fatal(err)
	}
	c.hears(codexBegins("t2"), codexSays("two"), codexRepeats("u3", "null", "x"), codexSays("three"), codexEnds("t2", "completed", ""))
	unread()
	if err := say(1, lastID); err != errTurnOver {
		t.Fatalf("a message for the turn that is over: %v", err)
	}
	// A turn that cannot begin has had its reply too.
	if err := say(2, lastID); err != nil {
		t.Fatal(err)
	}
	c.hears(`{"id":` + strings.TrimSpace(lastCall(c)) + `,"error":{"message":"no"}}`)
	unread()
	if err := say(2, strings.Replace(lastID, "4444", "5555", 1)); err != errTurnOver {
		t.Fatalf("a message for the turn that failed: %v", err)
	}
}

// lastCall is the number of the last request Codex was sent.
func lastCall(c *codexTalk) string {
	sent := c.writes()
	return jsonLine(sent[len(sent)-1]["id"])
}

// The Relay stores the person's words while it sends them. Where that failed it
// has them from the receipt.
func TestAReceiptCanSayTheWordsAgain(t *testing.T) {
	words := "blue <&> \"蓝\"\nand more"
	l := newLineTalk(t)
	l.accepts(1, firstID, "hello")
	for _, id := range []string{blueID, greenID} {
		if _, err := l.m.input(map[string]any{"session": l.s.id, "message": words, "message_id": id, "turn": float64(1), "echo": true}); err != nil {
			t.Fatal(err)
		}
	}
	l.hears(lifecycle(firstID, "started"), lineInit, lifecycle(blueID, "started"))
	l.s.mu.Lock()
	lines := append(slices.Clone(l.s.lines), l.s.untakenLocked()...)
	l.s.mu.Unlock()
	text := `,"text":"blue <&> \"蓝\"\nand more"}`
	want := []string{relayTaken(firstID, "next"), lineInit, strings.TrimSuffix(relayTaken(blueID, "current"), "}") + text,
		`{"type":"remote_arc","subtype":"message","message_id":"` + greenID + `","state":"untaken"` + text}
	if !sameLines(lines, want) {
		t.Fatalf("%q, want %q", lines, want)
	}
}

// A Relay whose call to open a session was not answered finds it by the run.
func TestASessionIsFoundByItsRun(t *testing.T) {
	m := New()
	for number, tag := range []string{"ar_0123456789ab", "ar_0123456789ab", "ar_ffffffffffff"} {
		s := &session{id: "as_" + string(rune('1'+number)), tag: tag, number: number}
		s.activity.turn = number + 4
		m.sessions[s.id] = s
	}
	read, err := m.Call("agent_session_read", map[string]any{"tag": "ar_0123456789ab", "turn": float64(5)}, protocol.Policy{})
	if got, _ := read.(map[string]any); err != nil || got["session"] != "as_2" || got["turn"] != 5 || got["running"] != true {
		t.Fatalf("%v %v", read, err)
	}
	for _, args := range []map[string]any{{"tag": "ar_000000000000"}, {}, {"tag": "ar_0123456789ab", "session": "as_9"}} {
		if _, err := m.Call("agent_session_read", args, protocol.Policy{}); err == nil || !strings.HasPrefix(err.Error(), "AGENT_SESSION_NOT_FOUND") {
			t.Errorf("%v: %v", args, err)
		}
	}
}

// Lines as the two write them, without what nobody here reads.
func TestAConversationSaysWhichMessagesItHas(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")
	write := func(path string, lines ...string) {
		t.Helper()
		path = filepath.Join(home, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	claude := []string{
		`{"type":"queue-operation","operation":"enqueue","content":"hello"}`,
		`{"type":"user","message":{"role":"user","content":"hello"},"uuid":"` + firstID + `"}`,
		`not JSON ` + lastID,
		`{"type":"assistant","message":{"content":[]},"uuid":"a","parentUuid":"` + greenID + `","user_message_uuids":["` + lastID + `"]}`,
		`{"type":"queue-operation","operation":"remove","commandUuid":"` + greenID + `"}`,
		`{"type":"attachment","attachment":{"type":"queued_command","prompt":"blue","source_uuid":"` + blueID + `"},"uuid":"b"}`,
	}
	write(".claude/projects/-work/"+ref+".jsonl", claude...)
	write(".remote-arc/accounts/claude/work/projects/-work/"+ref+".jsonl", claude[1])
	write(".codex/sessions/2026/12/27/rollout-2026-12-27T01-06-54-"+codexThread+".jsonl",
		`{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"UserMessage","id":"u1","client_id":"`+blueID+`"}}}`,
		`{"type":"event_msg","payload":{"type":"item_completed","item":{"type":"AgentMessage","id":"m1","client_id":"`+greenID+`"}}}`)
	all := []any{firstID, blueID, greenID, lastID}
	for name, c := range map[string]struct {
		args  map[string]any
		read  []string
		found bool
	}{
		"Claude Code":        {map[string]any{"session_ref": ref}, []string{firstID, blueID}, true},
		"another account":    {map[string]any{"session_ref": ref, "agent": "claude", "account": "work"}, []string{firstID}, true},
		"an account unused":  {map[string]any{"session_ref": ref, "account": "none"}, []string{}, false},
		"Codex":              {map[string]any{"session_ref": codexThread, "agent": "codex"}, []string{blueID}, true},
		"another's":          {map[string]any{"session_ref": ref, "agent": "codex"}, []string{}, false},
		"one it never began": {map[string]any{"session_ref": lastID}, []string{}, false},
	} {
		c.args["message_ids"] = all
		out, err := New().Call("agent_session_read", c.args, protocol.Policy{})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		got := out.(map[string]any)
		if read := slices.Sorted(slices.Values(got["read"].([]string))); !slices.Equal(read, c.read) || got["found"] != c.found || len(got) != 2 {
			t.Errorf("%s: %v, want %v %v", name, got, c.read, c.found)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".remote-arc", "accounts", "claude", "none")); err == nil {
		t.Error("looking made an account's folder")
	}
	for name, args := range map[string]map[string]any{
		"a path":            {"session_ref": "../../x", "message_ids": all},
		"no conversation":   {"message_ids": all},
		"no messages":       {"session_ref": ref, "message_ids": []any{}},
		"words":             {"session_ref": ref, "message_ids": []any{"password"}},
		"another agent":     {"session_ref": ref, "message_ids": all, "agent": "gemini"},
		"an account's path": {"session_ref": ref, "message_ids": all, "account": "../x"},
		"too many":          {"session_ref": ref, "message_ids": slices.Repeat([]any{firstID}, 101)},
	} {
		if out, err := New().Call("agent_session_read", args, protocol.Policy{}); err == nil {
			t.Errorf("%s was looked for: %v", name, out)
		}
	}
}
