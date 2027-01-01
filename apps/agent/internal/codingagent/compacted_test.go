package codingagent

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

const relayCompacted = `{"type":"remote_arc","subtype":"compacted"}`

// What Claude Code 2.1.358 prints as it shortens its conversation, without what
// nobody here reads. It asks for every part at once and goes on once it has them.
func hookAsks(part int, agent string) string {
	return fmt.Sprintf(`{"type":"control_request","request_id":"ask-%d","request":{"subtype":"hook_callback","callback_id":"compacted-%d","input":{"hook_event_name":"SessionStart","source":"compact"%s}}}`, part, part, agent)
}

const claudeShortened = `{"type":"system","subtype":"compact_boundary","compact_metadata":{"trigger":"auto"}}`

func asksForAll() (lines []string) {
	for part := range hookParts {
		lines = append(lines, hookAsks(part, ""))
	}
	return lines
}

func (l *lineTalk) again(turn int, id, text string) (any, error) {
	return l.m.input(map[string]any{"session": l.s.id, "message": text, "message_id": id, "turn": float64(turn), "after_compaction": true})
}

// writes returns what Claude Code was sent since the last call: each hook's
// request with the text it got.
func (l *lineTalk) writes() (sent [][2]string) {
	in := l.s.stdin.(*written)
	for _, line := range strings.Split(strings.TrimSpace(in.String()), "\n") {
		if strings.Contains(line, `"get_context_usage"`) {
			continue // asked after each turn, on its own (claude_context.go)
		}
		var value struct {
			Response struct {
				ID       string `json:"request_id"`
				Response struct {
					Hook struct {
						Name    string `json:"hookEventName"`
						Context string `json:"additionalContext"`
					} `json:"hookSpecificOutput"`
				} `json:"response"`
			} `json:"response"`
		}
		if json.Unmarshal([]byte(line), &value) == nil {
			sent = append(sent, [2]string{value.Response.ID, value.Response.Response.Hook.Context})
		}
	}
	in.Reset()
	return sent
}

// at is a session at work on its first turn.
func at(t *testing.T) *lineTalk {
	l := newLineTalk(t)
	l.accepts(1, firstID, "hello")
	l.hears(lineRunning, lifecycle(firstID, "started"), lineInit)
	l.writes()
	l.pushed(2)
	return l
}

func (l *lineTalk) told(from int, want ...string) {
	l.t.Helper()
	if got := l.s.lines[from:]; !sameLines(got, want) {
		l.t.Fatalf("the Relay was told\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestClaudeCodeKnowsAgainBeforeItGoesOn(t *testing.T) {
	l := at(t)
	from := len(l.s.lines)
	l.hears(asksForAll()[:hookParts-1]...)
	l.told(from)
	l.hears(hookAsks(hookParts-1, ""))
	l.told(from, relayCompacted) // once, and nothing of what it asked
	if sent := l.writes(); len(sent) != 0 {
		t.Fatalf("it was answered before the Relay was: %q", sent)
	}
	out, err := l.again(1, blueID, "the rules")
	if err != nil || out.(map[string]any)["state"] != messageTaken {
		t.Fatal(out, err)
	}
	if sent := l.writes(); !slices.Equal(sent, [][2]string{{"ask-0", "the rules"}, {"ask-1", ""}, {"ask-2", ""}, {"ask-3", ""}}) {
		t.Fatalf("%q", sent)
	}
	// A Relay that did not hear the answer sends it again.
	if out, err = l.again(1, blueID, "the rules"); err != nil || out.(map[string]any)["state"] != messageTaken || len(l.writes()) != 0 {
		t.Fatal(out, err)
	}
	if _, err = l.again(1, greenID, "the rules"); err != errTurnOver || len(l.writes()) != 0 {
		t.Fatalf("a second time: %v", err)
	}
	l.hears(claudeShortened, lineResult)
	l.told(from, relayCompacted, relayTaken(blueID, "current"), claudeShortened, lineResult)
	l.pushed(4) // and nothing is left unread
	if _, err = l.again(1, greenID, "the rules"); err != errTurnOver {
		t.Fatalf("after the turn: %v", err)
	}
}

// It must not become a message of its own: Claude Code would answer it.
func TestWhatClaudeCodeForgotNeverBeginsATurn(t *testing.T) {
	late := func(l *lineTalk, turn int) {
		t.Helper()
		if _, err := l.again(turn, blueID, "the rules"); err != errTurnOver || len(l.writes()) != 0 {
			t.Fatalf("too late: %v", err)
		}
	}
	l := at(t)
	late(l, 1) // it has not shortened anything

	l = at(t)
	from := len(l.s.lines)
	l.hears(asksForAll()...)
	late(l, 2)
	l.hears(`{"type":"control_cancel_request","request_id":"ask-1"}`) // it waited long enough
	l.told(from, relayCompacted)
	late(l, 1)
	// A question to the person that it takes back is the Relay's to hear.
	other := `{"type":"control_cancel_request","request_id":"q1"}`
	l.hears(other)
	l.told(from, relayCompacted, other)

	l = at(t)
	l.hears(append(asksForAll(), lineResult)...) // it was stopped meanwhile
	late(l, 1)
	l.accepts(2, greenID, "next")
	l.writes()
	late(l, 2)

	// The next time counts by itself.
	l = at(t)
	l.hears(asksForAll()...)
	l.hears(hookAsks(0, ""))
	late(l, 1)

	// An agent it started for itself shortens a conversation of its own.
	l = at(t)
	from = len(l.s.lines)
	l.hears(hookAsks(0, `,"agent_id":"a81388043aa52831a"`))
	l.told(from)
	if sent := l.writes(); !slices.Equal(sent, [][2]string{{"ask-0", ""}}) {
		t.Fatalf("%q", sent)
	}
}

// A Relay that does not answer would only make Claude Code wait.
func TestClaudeCodeAsksOnlyWhereTheRelayAnswers(t *testing.T) {
	a := &activity{}
	for _, tells := range []bool{false, true} {
		line := jsonLine((&claudeCode{a: a, id: "as_1", tells: tells}).opening()[0])
		if strings.Contains(line, `"SessionStart":[{"hookCallbackIds":["compacted-0","compacted-1","compacted-2","compacted-3"],"matcher":"compact","timeout":15}]`) != tells {
			t.Fatal(line)
		}
	}
	// Such a session begins like any other.
	r := newReader(t, "now", map[string]any{"prompt": "hello", "message_id": firstID, "turn": 1.0, "answers_compacted": true})
	r.until(`"type":"result"`, 1)
	r.told("taken first next", "turn", "read hello", "result")

	l := newLineTalk(t)
	if _, err := l.m.input(map[string]any{"session": "as_1", "message": "x", "message_id": blueID, "after_compaction": true}); err == nil || err == errTurnOver {
		t.Fatalf("without its turn: %v", err)
	}
}

func TestALongTextIsCutWhereALineEnds(t *testing.T) {
	line := strings.Repeat("规矩😀", 100) + "\n" // 401 units of UTF-16
	for _, text := range []string{"", "short", strings.Repeat(line, 60), strings.Repeat("字", 3*hookPartMax+5)} {
		parts := hookTexts(text)
		if len(parts) != hookParts || strings.Join(parts, "") != text {
			t.Fatalf("%d parts of %d characters", len(parts), len(text))
		}
		for i, part := range parts {
			if size := len([]rune(part)) + strings.Count(part, "😀"); size > hookPartMax {
				t.Fatalf("part %d has %d characters", i, size)
			}
			if strings.Contains(text, "\n") && part != "" && !strings.HasSuffix(part, "\n") {
				t.Fatalf("part %d ends within a line", i)
			}
		}
	}
	if hookTexts(strings.Repeat("字", hookParts*hookPartMax+1)) != nil {
		t.Fatal("a text that does not fit lost its end")
	}
}

func TestCodexKnowsAgainInTheTurnItIsAt(t *testing.T) {
	compacted := func(event string) string {
		return `{"method":"item/` + event + `","params":{"item":{"type":"contextCompaction","id":"z1"},"#"}}`
	}
	again := func(c *codexTalk, turn int) error {
		_, err := c.m.say(c.s, incoming{id: blueID, text: "the rules", turn: turn, aside: true})
		return err
	}
	begin := func(version string) *codexTalk {
		c := newCodexTalk(t, version, nil).open()
		if _, err := c.m.say(c.s, incoming{id: firstID, text: "hello", turn: 1}); err != nil {
			t.Fatal(err)
		}
		return c
	}
	if idle := newCodexTalk(t, "0.180.0", nil).open(); idle.s.speaker.join(&sentMessage{}) != nil {
		t.Fatal("it began a turn")
	}
	c := begin("0.180.0")
	if err := again(c, 1); err != errTurnOver {
		t.Fatalf("before the turn has begun: %v", err)
	}
	c.hears(codexBegins("t1"), codexRepeats("u1", `"`+firstID+`"`, "hello"))
	c.writes()
	c.told(c.hears(compacted("started")))
	c.told(c.hears(compacted("completed")), relayCompacted)
	if err := again(c, 1); err != nil {
		t.Fatal(err)
	}
	c.wrote("turn/steer the rules")
	c.told(c.hears(codexRepeats("u2", `"`+blueID+`"`, "the rules"), codexSays("done"), codexUsage, codexEnds("t1", "completed", "")),
		relayTaken(blueID, "current"), relaySays("done"), relayDone)
	c.wrote()

	// The turn ended before Codex read it: it is not sent again, and the turn is over.
	c = begin("0.180.0")
	c.hears(codexBegins("t1"), codexRepeats("u1", `"`+firstID+`"`, "hello"), compacted("completed"))
	if err := again(c, 1); err != nil {
		t.Fatal(err)
	}
	c.writes()
	c.told(c.hears(codexUsage, codexEnds("t1", "completed", "")), relayDone)
	c.wrote()
	if unread := c.s.activity.unread(); len(unread) != 0 || !c.s.activity.over {
		t.Fatalf("the turn goes on for %q", unread)
	}

	// Noted down as the turn ends: Codex has it for the next one.
	c = begin("0.150.0")
	c.hears(codexBegins("t1"), codexRepeats("u1", "null", "hello"), codexSays("done"))
	if err := again(c, 1); err != nil {
		t.Fatal(err)
	}
	c.writes()
	c.told(c.hears(codexRepeats("u2", "null", "the rules"), codexUsage, codexEnds("t1", "completed", "")), relayTaken(blueID, "current"), relayDone)
	c.wrote()

	c = begin("0.120.0") // nothing joins its turn
	c.hears(codexBegins("t1"), codexRepeats("u1", "null", "hello"))
	if err := again(c, 1); err != errTurnOver {
		t.Fatalf("an older Codex: %v", err)
	}
}
