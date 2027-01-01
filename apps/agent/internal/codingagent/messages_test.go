package codingagent

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

const (
	firstID = "0d5a6f2e-1111-4a5b-8c6d-000000000001"
	blueID  = "0d5a6f2e-2222-4a5b-8c6d-000000000002"
	greenID = "0d5a6f2e-3333-4a5b-8c6d-000000000003"
)

// TestHelperReadingClaude stands in for how Claude Code reads its messages, in
// the order 2.1.358 prints it. "ask" makes it wait for the person's answer in
// the middle of a turn. FAKE_READS says what it does with a message that came
// in the meantime: "now" reads it in the same turn; "late" had just finished
// and begins another turn with it; "old" is a version that never says when it
// read a message, and here must not be told anything during a turn.
func TestHelperReadingClaude(t *testing.T) {
	how := os.Getenv("FAKE_READS")
	if how == "" {
		return
	}
	type message struct{ id, text string }
	var queue []message
	asked := false
	say := func(format string, args ...any) { fmt.Printf(format+"\n", args...) }
	tell := func(m message, state string) {
		if how != "old" {
			say(`{"type":"command_lifecycle","command_uuid":%q,"state":%q}`, m.id, state)
		}
	}
	read := func(m message) {
		say(`{"type":"assistant","message":{"content":[{"type":"text","text":"read %s"}]}}`, m.text)
	}
	begin := func(m message) {
		say(lineRunning)
		tell(m, "queued")
		tell(m, "started")
		say(lineInit)
		read(m)
		if asked = m.text == "ask"; asked {
			say(lineAsks + "\n" + lineQuestion)
			return
		}
		say(lineResult)
		tell(m, "completed")
		say(lineIdle)
	}
	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
		var line struct {
			Type, UUID, Priority string
			Message              struct{ Content string }
		}
		json.Unmarshal(in.Bytes(), &line)
		next := message{line.UUID, line.Message.Content}
		switch {
		case line.Type == "user" && (!uuid.MatchString(line.UUID) || line.Priority != "next"):
			say(`{"type":"assistant","error":"a message without an id, or not for the turn at work"}`)
		case line.Type == "user" && asked:
			queue = append(queue, next)
			tell(next, "queued")
			if how == "old" {
				read(message{text: "too early: " + next.text})
			}
		case line.Type == "user":
			begin(next)
		case line.Type == "control_response" && asked:
			asked = false
			waiting := queue
			queue = nil
			say(lineRunning)
			if how == "now" {
				for _, m := range waiting {
					tell(m, "started")
					read(m)
					tell(m, "completed")
				}
				waiting = nil
			}
			say(lineResult)
			if len(waiting) == 0 {
				say(lineIdle)
			}
			for _, m := range waiting {
				begin(m)
			}
		}
	}
	os.Exit(0)
}

// reader is one session with that Claude Code, and what the Relay heard of it.
type reader struct {
	t       *testing.T
	m       *Manager
	p       protocol.Policy
	session string
	lines   []string
}

func newReader(t *testing.T, how string, first map[string]any) *reader {
	t.Helper()
	root := t.TempDir()
	r := &reader{t: t, m: New(), p: protocol.Policy{WorkspaceRoots: []string{root}}}
	r.m.Command = func(string, ...string) *exec.Cmd {
		cmd := exec.Command(os.Args[0], "-test.run=TestHelperReadingClaude")
		cmd.Env = append(os.Environ(), "FAKE_READS="+how)
		return cmd
	}
	args := map[string]any{"agent": "claude", "tag": "ar_0123456789ab", "session_ref": ref, "mode": "acceptEdits", "cwd": root}
	for key, value := range first {
		args[key] = value
	}
	started, err := r.m.Call("agent_session_start", args, r.p)
	if err != nil {
		t.Fatal(err)
	}
	r.session = started.(map[string]any)["session"].(string)
	t.Cleanup(func() { // Windows can remove the folder only once nothing runs in it.
		r.m.StopAll()
		<-r.m.sessions[r.session].gone
	})
	return r
}

func (r *reader) input(args map[string]any) (map[string]any, error) {
	args["session"] = r.session
	out, err := r.m.Call("agent_session_input", args, r.p)
	if err != nil {
		return nil, err
	}
	return out.(map[string]any), nil
}

func (r *reader) tell(id, text, want string) {
	r.t.Helper()
	out, err := r.input(map[string]any{"message": text, "message_id": id})
	if err != nil || out["state"] != want || out["message_id"] != id || out["ok"] != true {
		r.t.Fatalf("%s: %v %v, want it %s", text, out, err, want)
	}
}

func (r *reader) answer() {
	r.t.Helper()
	if _, err := r.input(map[string]any{"request_id": "req-1", "behavior": "allow"}); err != nil {
		r.t.Fatal(err)
	}
}

// until collects what the Relay is sent, until it has `times` lines with text.
func (r *reader) until(text string, times int) {
	r.t.Helper()
	count := func() (n int) {
		for _, line := range r.lines {
			if strings.Contains(line, text) {
				n++
			}
		}
		return n
	}
	if count() < times {
		events(r.t, r.m, func(_ []string, e Event) bool { r.lines = append(r.lines, e.Lines...); return count() >= times })
	}
}

// story is what the Relay was told, without what is the same each time.
func (r *reader) story() (out []string) {
	for _, line := range r.lines {
		var event struct {
			Type, Subtype, State, Turn string
			MessageID                  string `json:"message_id"`
			Message                    struct{ Content []struct{ Text string } }
		}
		json.Unmarshal([]byte(line), &event)
		switch event.Type {
		case "remote_arc":
			out = append(out, strings.TrimSpace(event.State+" "+map[string]string{firstID: "first", blueID: "blue", greenID: "green"}[event.MessageID]+" "+event.Turn))
		case "assistant":
			out = append(out, event.Message.Content[0].Text)
		case "system":
			if event.Subtype != "init" {
				r.t.Errorf("the Relay was sent what only this Agent asked for: %s", line)
			}
			out = append(out, "turn")
		case "result":
			out = append(out, "result")
		case "control_request":
			out = append(out, "asks")
		default:
			r.t.Errorf("the Relay was sent %s", line)
		}
	}
	return out
}

func (r *reader) told(want ...string) {
	r.t.Helper()
	if got := r.story(); !slices.Equal(got, want) {
		r.t.Fatalf("the Relay was told\n%q, want\n%q", got, want)
	}
}

// A message goes in while Claude Code works. The Relay reads in the session's
// own output whether it joined the turn or began another, and one it sends again
// because it heard no answer is passed on once.
func TestAMessageReachesASessionAtWork(t *testing.T) {
	r := newReader(t, "now", map[string]any{"prompt": "ask", "message_id": firstID})
	r.tell(blueID, "blue", messageWaiting) // before it has even begun
	r.until("can_use_tool", 1)
	r.tell(blueID, "blue", messageWaiting)
	r.tell(greenID, "green", messageWaiting)
	r.answer()
	r.until(`"type":"result"`, 1)
	r.told("taken first next", "turn", "read ask", "asks",
		"taken blue current", "read blue", "taken green current", "read green", "result")

	r.tell(blueID, "blue", messageTaken)
	r.tell(firstID, "ask", messageTaken)
	last := strings.Replace(greenID, "3", "4", 1)
	r.tell(last, "bye", messageWaiting)
	r.until(`"type":"result"`, 2)
	if got := r.story()[9:]; !slices.Equal(got, []string{"taken  next", "turn", "read bye", "result"}) {
		t.Fatalf("the next message, after two that came again: %q", got)
	}
}

func TestAMessageThatComesAsTheTurnEndsBeginsTheNext(t *testing.T) {
	r := newReader(t, "late", map[string]any{"prompt": "ask", "message_id": firstID})
	r.until("can_use_tool", 1)
	r.tell(blueID, "blue", messageWaiting)
	r.answer()
	r.until(`"type":"result"`, 2)
	r.told("taken first next", "turn", "read ask", "asks", "result",
		"taken blue next", "turn", "read blue", "result")
}

// An older Claude Code does not say when it reads a message. It is told one at
// a time, each when the turn before is over, so that is known all the same.
func TestAnOlderClaudeCodeIsToldWhenItsTurnIsOver(t *testing.T) {
	r := newReader(t, "old", map[string]any{"prompt": "ask", "message_id": firstID})
	r.until("can_use_tool", 1)
	r.tell(blueID, "blue", messageWaiting)
	r.tell(greenID, "green", messageWaiting)
	r.tell(blueID, "blue", messageWaiting)
	r.answer()
	r.until(`"type":"result"`, 3)
	r.told("taken first next", "turn", "read ask", "asks", "result",
		"taken blue next", "turn", "read blue", "result", "taken green next", "turn", "read green", "result")
}

// What a session did not read before it ended is named, so the Relay can send
// it to the next one and nothing else: not what was read, even if it is asked
// after the end.
func TestMessagesASessionEndedWithoutReadingAreNamed(t *testing.T) {
	for _, how := range []string{"now", "old"} {
		t.Run(how, func(t *testing.T) {
			r := newReader(t, how, map[string]any{"prompt": "ask", "message_id": firstID})
			r.until("can_use_tool", 1)
			r.tell(blueID, "blue", messageWaiting)
			if _, err := r.m.Call("agent_session_stop", map[string]any{"session": r.session}, r.p); err != nil {
				t.Fatal(err)
			}
			r.until(messageUntaken, 1)
			r.told("taken first next", "turn", "read ask", "asks", "untaken blue")
			read, err := r.m.Call("agent_session_read", map[string]any{"session": r.session}, r.p)
			if err != nil || !slices.Equal(read.(map[string]any)["lines"].([]string), r.lines) {
				t.Fatalf("a Relay that missed the end reads %v %v", read, err)
			}
			r.tell(firstID, "ask", messageTaken)
			if _, err := r.input(map[string]any{"message": "blue", "message_id": blueID}); err == nil || !strings.HasPrefix(err.Error(), "AGENT_SESSION_ENDED") {
				t.Fatalf("an unread message after the end: %v", err)
			}
		})
	}
}

// A Relay that gives no id gets what it always got: the message goes in at once
// and no line speaks of it.
func TestAMessageWithoutAnIDIsPassedOnAsBefore(t *testing.T) {
	r := newReader(t, "old", map[string]any{"prompt": "ask"})
	r.until("can_use_tool", 1)
	if out, err := r.input(map[string]any{"message": "blue"}); err != nil || len(out) != 1 || out["ok"] != true {
		t.Fatalf("%v %v", out, err)
	}
	r.until("too early: blue", 1)
	r.told("turn", "read ask", "asks", "read too early: blue")
}

func TestAMessageIDIsAUUID(t *testing.T) {
	r := newReader(t, "now", map[string]any{"prompt": "hello"})
	r.until(`"type":"result"`, 1)
	for _, id := range []string{"1", strings.ToUpper(blueID), blueID + "\n", "../" + blueID} {
		if _, err := r.input(map[string]any{"message": "blue", "message_id": id}); err == nil || !strings.Contains(err.Error(), "message_id") {
			t.Errorf("%q: %v", id, err)
		}
		if _, err := r.m.Call("agent_session_start", map[string]any{"agent": "claude", "tag": "ar_0123456789ab", "session_ref": ref,
			"mode": "acceptEdits", "cwd": r.p.WorkspaceRoots[0], "prompt": "hello", "message_id": id}, r.p); err == nil || !strings.Contains(err.Error(), "message_id") {
			t.Errorf("a session opened with %q: %v", id, err)
		}
	}
	for range 50 {
		if id := newMessageID(); !uuid.MatchString(id) || id[14] != '4' || !strings.ContainsRune("89ab", rune(id[19])) {
			t.Fatalf("%q is not a random UUID", id)
		}
	}
}

type written struct{ bytes.Buffer }

func (*written) Close() error { return nil }

// A held message goes in at the first line that says the turn is over,
// whichever the version prints, and never stays behind.
func TestAHeldMessageGoesInWhenTheTurnIsOver(t *testing.T) {
	own := strings.Replace(lineResult, "done", "the cost so far", 1)
	for _, c := range []struct {
		name          string
		before, after string // around the second message
		told          []string
	}{
		{"a version that does not say its state", lineInit, lineResult, []string{"taken first next", "turn", "result"}},
		{"a message between the result and the state", lineRunning + "\n" + lineInit + "\n" + lineResult, lineIdle, []string{"taken first next", "turn", "result"}},
		{"a command of its own, answered without a turn", "", own, []string{"taken first next", "result"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			m, in := New(), &written{}
			s := &session{stdin: in}
			s.speaker = &claudeCode{a: &s.activity, id: s.id}
			say := func(id, text string) {
				if state, err := m.say(s, incoming{id: id, text: text}); err != nil || state != messageWaiting {
					t.Fatalf("%s: %v %v", text, state, err)
				}
			}
			say(firstID, "first")
			m.readOut(s, strings.NewReader(c.before+"\n"))
			in.Reset()
			say(blueID, "blue")
			if in.Len() != 0 {
				t.Fatalf("told during the turn: %s", in)
			}
			m.readOut(s, strings.NewReader(c.after+"\n"))
			if !strings.Contains(in.String(), `"content":"blue"`) || strings.Count(in.String(), `"type":"user"`) != 1 {
				t.Fatalf("after the turn it was told %q", in)
			}
			r := &reader{t: t, lines: s.lines}
			r.told(c.told...)
		})
	}
}
