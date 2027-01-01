package codingagent

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

const draftRun = "ar_0123456789ab"

// writer is a session whose agent prints what the test says. Its last piece went
// out just now and the pace is an hour, so nothing goes before the test lets it.
type writer struct {
	t *testing.T
	m *Manager
	s *session
}

func newWriter(t *testing.T, m *Manager, s *session) *writer {
	m.pace = time.Hour
	s.id, s.tag, s.pushedAt = "as_1", draftRun, time.Now()
	s.activity.draft.sentAt = s.pushedAt
	return &writer{t, m, s}
}

func newClaudeWriter(t *testing.T) *writer {
	s := &session{stdin: &written{}}
	s.speaker = &claudeCode{a: &s.activity, id: "as_1"}
	return newWriter(t, New(), s)
}

func (w *writer) prints(lines ...string) {
	w.m.readOut(w.s, strings.NewReader(strings.Join(lines, "\n")+"\n"))
}

// now lets the piece that waits go out, as when its time has come.
func (w *writer) now() {
	w.s.mu.Lock()
	defer w.s.mu.Unlock()
	w.m.dueLocked(w.s)
}

// wants checks what went to the Relay since the last time: "draft/piece text", with
// the first piece "draft/piece after n: text" and with the last "draft/piece line n",
// and "lines from+count".
func (w *writer) wants(what string, want ...string) {
	w.t.Helper()
	got := []string{}
	for len(w.m.Events()) > 0 {
		e := <-w.m.Events()
		switch d := e.Draft; {
		case d == nil:
			got = append(got, fmt.Sprintf("lines %d+%d", e.From, len(e.Lines)))
		case d.Line != nil:
			got = append(got, fmt.Sprintf("%d/%d line %d%s", d.Draft, d.Piece, *d.Line, d.Text))
		case d.After != nil:
			got = append(got, fmt.Sprintf("%d/%d after %d: %s", d.Draft, d.Piece, *d.After, d.Text))
		default:
			got = append(got, fmt.Sprintf("%d/%d %s", d.Draft, d.Piece, d.Text))
		}
	}
	if !slices.Equal(got, append([]string{}, want...)) {
		w.t.Fatalf("%s: the Relay got %q, want %q", what, got, want)
	}
}

func part(event string) string {
	return `{"type":"stream_event","event":` + event + `,"parent_tool_use_id":null}`
}

func quoted(text string) string {
	words, _ := json.Marshal(text)
	return string(words)
}

var partMessage, partText = part(`{"type":"message_start","message":{"content":[]}}`), part(`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}`)

func partWords(text string) string {
	return part(`{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":` + quoted(text) + `}}`)
}

func claudeSays(text string) string {
	return `{"type":"assistant","message":{"content":[{"type":"text","text":` + quoted(text) + `}]},"parent_tool_use_id":null}`
}

func TestASentenceIsSentAsItIsWritten(t *testing.T) {
	w := newClaudeWriter(t)
	w.m.Follow([]string{"ar_ffffffffffff", draftRun}, nil)
	w.prints(`{"type":"system","subtype":"init"}`, partMessage, partText, partWords("I look "), partWords("at "))
	w.wants("before its time")
	w.now()
	w.wants("all that is new goes in one piece", "2/0 after 1: I look at ")
	w.prints(partWords("the tests."))
	w.wants("within the pace")
	w.now()
	w.wants("only what is new since", "2/1 the tests.")
	w.now()
	w.wants("nothing is new")
	// The whole is a line like every other, and the last piece goes out before it.
	w.prints(claudeSays("I look at the tests."), part(`{"type":"content_block_stop","index":0}`))
	w.m.flush(w.s, false)
	w.wants("whole", "2/2 line 1", "lines 0+2")
	if want := []string{`{"type":"system","subtype":"init"}`, claudeSays("I look at the tests.")}; !slices.Equal(w.s.lines, want) {
		t.Fatalf("the parts are kept as lines: %q", w.s.lines)
	}
	// The next one can begin before that line went out: its page still hears where the first is.
	w.prints(partText, partWords("Two"))
	w.now()
	w.prints(claudeSays("Two."), partText, partWords("Three"))
	w.now()
	w.wants("one after another", "3/0 after 2: Two", "3/1 line 2", "4/0 after 3: Three")
}

func TestTheFirstPieceDoesNotWaitForThePace(t *testing.T) {
	w := newClaudeWriter(t)
	w.s.activity.draft.sentAt = time.Time{}
	w.s.activity.turn = 7
	w.m.Follow([]string{draftRun}, nil)
	w.prints(partText, partWords("Hello"))
	select {
	case e := <-w.m.Events():
		if sent, _ := json.Marshal(e.Message()); string(sent) != `{"type":"agent_session_draft","session":"as_1","tag":"ar_0123456789ab","turn":7,"draft":2,"piece":0,"text":"Hello","after":0}` {
			t.Fatalf("got %s", sent)
		}
	case <-time.After(time.Minute):
		t.Fatal("the first piece waits for the hour to be over")
	}
	w.s.mu.Lock()
	defer w.s.mu.Unlock()
	if wait := w.m.untilDraftLocked(w.s); wait < 59*time.Minute {
		t.Fatalf("the one after it waits only %v", wait)
	}
}

func TestWhereNobodyLooksNothingIsSent(t *testing.T) {
	w := newClaudeWriter(t)
	w.prints(partText, partWords("Nobody "))
	w.now()
	w.wants("no page shows any run")
	w.m.Follow([]string{"ar_ffffffffffff"}, nil)
	w.prints(partWords("reads "))
	w.now()
	w.wants("a page shows another run")
	// A page that comes in the middle of a sentence gets it from its beginning.
	w.m.Follow([]string{draftRun}, nil)
	w.prints(partWords("this."))
	w.now()
	w.wants("a page came", "2/0 after 0: Nobody reads this.")
	// The last page left: no piece after that, not even the last one.
	w.prints(partWords(" Or so."))
	w.m.Follow(nil, nil)
	w.now()
	w.prints(partWords(" It seems."), claudeSays("Nobody reads this. Or so. It seems."))
	w.now()
	w.m.flush(w.s, false)
	w.wants("the page left", "lines 0+1")
}

func TestAPageThatComesBackGetsTheSentenceAnew(t *testing.T) {
	w := newClaudeWriter(t)
	w.m.Follow([]string{draftRun}, nil)
	w.prints(partText, partWords("One "))
	w.now()
	w.m.Follow(nil, nil)
	w.prints(partWords("two "))
	w.now()
	w.m.Follow([]string{draftRun}, nil)
	w.prints(partWords("three"))
	w.now()
	w.wants("as another draft, whole", "2/0 after 0: One ", "3/0 after 0: One two three")
}

func TestOnlyWhatIsSaidToThePersonIsDrafted(t *testing.T) {
	w := newClaudeWriter(t)
	w.m.Follow([]string{draftRun}, nil)
	tool := `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Write","input":{"content":"\"stream_event\" private"}}]},"parent_tool_use_id":null}`
	w.prints(
		part(`{"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":""}}`),
		part(`{"type":"content_block_delta","index":0,"delta":{"type":"thinking_delta","thinking":"private"}}`),
		part(`{"type":"content_block_start","index":1,"content_block":{"type":"tool_use","id":"t","name":"Write","input":{}}}`),
		part(`{"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"private"}}`),
		tool,
		strings.Replace(partText, "null", `"tu_1"`, 1), strings.Replace(partWords("of an agent it started"), `:null}`, `:"tu_1"}`, 1))
	w.now()
	w.wants("thoughts, input and another agent's words")
	if !slices.Equal(w.s.lines, []string{tool}) {
		t.Fatalf("lines: %q", w.s.lines)
	}
	// What an agent it started says whole does not end its own sentence.
	w.prints(partText, partWords("Mine "))
	w.now()
	w.prints(strings.Replace(claudeSays("done"), `:null}`, `:"tu_1"}`, 1), partWords("goes on."))
	w.now()
	w.wants("its own sentence", "3/0 after 1: Mine ", "3/1 goes on.")
}

func TestASentenceThatBreaksOffIsTakenBack(t *testing.T) {
	for name, line := range map[string]string{
		"the message begins anew": partMessage,
		"the turn was stopped":    `{"type":"result","subtype":"error_during_execution"}`,
	} {
		w := newClaudeWriter(t)
		w.m.Follow([]string{draftRun}, nil)
		w.prints(partText, partWords("I was abo"))
		w.now()
		w.prints(line)
		w.now()
		w.wants(name, "2/0 after 0: I was abo", "2/1 line -1")
	}
}

func TestALongSentenceGoesInPieces(t *testing.T) {
	w := newClaudeWriter(t)
	w.m.Follow([]string{draftRun}, nil)
	words := strings.Repeat("一二三四五", draftMost/15)
	w.prints(partText, partWords(words[:draftMost/2/15*15]), partWords(words[draftMost/2/15*15:]), partWords("too much"), partWords("."))
	var got string
	for i := 0; ; i++ {
		w.now()
		if len(w.m.Events()) == 0 {
			break
		}
		d := (<-w.m.Events()).Draft
		if d.Piece != i || len(d.Text) > draftPiece || !utf8.ValidString(d.Text) {
			t.Fatalf("piece %d is %d with %d bytes", i, d.Piece, len(d.Text))
		}
		got += d.Text
	}
	if got != words {
		t.Fatalf("got %d bytes of %d", len(got), len(words))
	}
}

func TestCodexDrafts(t *testing.T) {
	c := newCodexTalk(t, "0.180.0", nil).open()
	w := newWriter(t, c.m, c.s)
	w.m.Follow([]string{draftRun}, nil)
	c.say(firstID, "go")
	delta := func(kind, thread, text string) string {
		return `{"method":"item/` + kind + `/delta","params":{"threadId":"` + thread + `","turnId":"t1","itemId":"m1","delta":` + quoted(text) + `}}`
	}
	c.hears(codexBegins("t1"), codexRepeats("u1", `"`+firstID+`"`, "go"),
		`{"method":"item/started","params":{"item":{"type":"agentMessage","id":"m1","text":""},"#"}}`,
		delta("agentMessage", codexThread, "I look "), delta("agentMessage", "another", "not mine"),
		delta("reasoning/text", codexThread, "private"), delta("commandExecution/output", codexThread, "private"),
		delta("agentMessage", codexThread, "at it."))
	w.now()
	c.hears(`{"method":"item/completed","params":{"item":{"type":"agentMessage","id":"m1","text":"I look at it."},"#"}}`)
	w.m.flush(w.s, false)
	last := c.s.next() - 1
	w.wants("Codex", fmt.Sprintf("2/0 after %d: I look at it.", last), fmt.Sprintf("2/1 line %d", last), fmt.Sprintf("lines 0+%d", c.s.next()))
	if !strings.Contains(c.s.lines[last], "I look at it.") || last == 0 {
		t.Fatalf("line %d is %q", last, c.s.lines[last])
	}
}

// Claude Code is asked for the parts by a variable: a version that does not know the
// option would not start at all.
func TestClaudeCodeIsAskedForTheParts(t *testing.T) {
	m := New()
	var made *exec.Cmd
	m.Command = func(string, ...string) *exec.Cmd {
		made = exec.Command(os.Args[0])
		return made
	}
	if _, err := m.claudeStart(map[string]any{"session_ref": ref, "mode": "plan"}, "as_1"); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(made.Env, "CLAUDE_CODE_INCLUDE_PARTIAL_MESSAGES=1") || slices.Contains(made.Args, "--include-partial-messages") {
		t.Fatalf("%q", made.Args)
	}
}
