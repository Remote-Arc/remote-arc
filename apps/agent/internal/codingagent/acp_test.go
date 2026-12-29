package codingagent

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

const (
	acpThread = "ses_abc" // never a UUID with some programs
	lateID    = "0d5a6f2e-1111-4a5b-8c6d-0000000000ff"
)

// acpArgs is a start as the Relay sends it, with what a test changes in `acp`.
func acpArgs(changes map[string]any) map[string]any {
	words := map[string]any{
		"initialize": map[string]any{"protocolVersion": 1.0},
		"open":       []any{map[string]any{"method": "session/new"}},
		"asks":       map[string]any{"session/request_permission": map[string]any{"outcome": map[string]any{"outcome": "cancelled"}}},
		"text":       map[string]any{"agent_message_chunk": "reply", "agent_thought_chunk": "thought"},
		"latest": map[string]any{
			"tool_call_update": map[string]any{"by": "toolCallId", "quiet": []any{"content", "rawOutput"}},
			"usage_update":     map[string]any{"quiet": []any{"*"}},
		},
		"drop": []any{"available_commands_update", "_x/noise"},
	}
	for name, value := range changes {
		words[name] = value
	}
	return map[string]any{"agent": "acp", "run": map[string]any{"program": "someone", "args": []any{"acp"}}, "acp": words}
}

// acpTalk is a session spoken to as if by a program that speaks the protocol.
type acpTalk struct {
	t      *testing.T
	m      *Manager
	s      *session
	in     *written
	opened chan error
}

func newACPTalk(t *testing.T, args map[string]any) *acpTalk {
	t.Helper()
	m := New()
	m.Command = someone
	start, err := m.acpStart(args, "/work", protocol.Policy{})
	if err != nil {
		t.Fatal(err)
	}
	c := &acpTalk{t: t, m: m, s: &session{}, in: &written{}, opened: start.opened}
	c.s.stdin, c.s.speaker = c.in, start.speaker(&c.s.activity)
	if err := m.write(c.s, c.s.speaker.opening()...); err != nil {
		t.Fatal(err)
	}
	return c
}

// open answers up to where the conversation is there, for a version of the protocol.
func (c *acpTalk) open(version string) *acpTalk {
	c.t.Helper()
	c.hears(`{"jsonrpc":"2.0","id":"ra:initialize","result":{"protocolVersion":` + version + `}}`)
	c.hears(`{"jsonrpc":"2.0","id":"ra:open","result":{"sessionId":"` + acpThread + `"}}`)
	c.writes()
	return c
}

func (c *acpTalk) hears(lines ...string) []string {
	before := len(c.s.lines)
	c.m.readOut(c.s, strings.NewReader(strings.Join(lines, "\n")+"\n"))
	return append([]string{}, c.s.lines[before:]...)
}

func (c *acpTalk) writes() string {
	defer c.in.Reset()
	return strings.TrimSpace(c.in.String())
}

func (c *acpTalk) wrote(want ...string) {
	c.t.Helper()
	got := []string{}
	if all := c.writes(); all != "" {
		got = strings.Split(all, "\n")
	}
	if !sameLines(got, want) {
		c.t.Fatalf("it was sent\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func (c *acpTalk) told(got []string, want ...string) {
	c.t.Helper()
	if !sameLines(got, want) {
		c.t.Fatalf("the Relay was told\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func (c *acpTalk) say(id, text string) {
	c.t.Helper()
	if state, err := c.m.say(c.s, incoming{id: id, text: text}); err != nil || state != messageWaiting {
		c.t.Fatalf("%s: %s %v", text, state, err)
	}
}

func (c *acpTalk) input(args map[string]any) error {
	c.m.sessions["as_1"] = c.s
	args["session"] = "as_1"
	_, err := c.m.input(args)
	return err
}

func acpUpdated(update string) string {
	return `{"jsonrpc":"2.0","method":"session/update","params":{"sessionId":"` + acpThread + `","update":` + update + `}}`
}

func acpWrites(kind, text string) string {
	return acpUpdated(`{"sessionUpdate":"agent_` + kind + `_chunk","messageId":"m1","content":{"type":"text","text":` + quoted(text) + `}}`)
}

func acpPrompt(number int, text string) string {
	return fmt.Sprintf(`{"jsonrpc":"2.0","id":"ra:say:%d","method":"session/prompt","params":{"sessionId":"%s","prompt":[{"type":"text","text":"%s"}]}}`, number, acpThread, text)
}

func acpJoins(number int, method, text string) string {
	return strings.NewReplacer("ra:say:", "ra:join:", "session/prompt", method).Replace(acpPrompt(number, text))
}

func acpDone(number int, reason string) string {
	return fmt.Sprintf(`{"jsonrpc":"2.0","id":"ra:say:%d","result":{"stopReason":"%s"}}`, number, reason)
}

func TestAProgramIsOpenedAsTheRelaySays(t *testing.T) {
	args := acpArgs(map[string]any{
		"before": []any{
			map[string]any{"method": "authenticate", "params": map[string]any{"methodId": "key"}, "optional": true},
			map[string]any{"method": "never", "needs": "agentCapabilities.nothing"},
			map[string]any{"method": "never", "needs": "agentCapabilities.off"},
		},
		"open": []any{
			map[string]any{"method": "session/resume", "params": map[string]any{"sessionId": acpThread}, "needs": "agentCapabilities.sessionCapabilities.resume"},
			map[string]any{"method": "session/load", "params": map[string]any{"sessionId": acpThread}, "needs": "agentCapabilities.loadSession", "replays": true},
		},
		"after": []any{map[string]any{"method": "session/set_config_option", "params": map[string]any{"configId": "model", "value": "a/b"}}},
	})
	args["servers"] = []any{map[string]any{"name": agentsServerName, "url": "https://relay.example/mcp/agents", "token": testAgentsToken, "allow": []any{}}}
	c := newACPTalk(t, args)
	c.wrote(`{"jsonrpc":"2.0","id":"ra:initialize","method":"initialize","params":{"protocolVersion":1}}`)
	c.say(firstID, "hello")

	agreed := `{"jsonrpc":"2.0","id":"ra:initialize","result":{"protocolVersion":1,"agentCapabilities":{"loadSession":true,"off":false}}}`
	c.told(c.hears(agreed), agreed)
	c.wrote(`{"jsonrpc":"2.0","id":"ra:before:0","method":"authenticate","params":{"methodId":"key"}}`)
	refused := `{"jsonrpc":"2.0","id":"ra:before:0","error":{"code":-32603,"message":"no"}}`
	c.told(c.hears(refused), refused)
	c.wrote(`{"jsonrpc":"2.0","id":"ra:open","method":"session/load","params":{"sessionId":"` + acpThread + `","cwd":"/work","mcpServers":[{"type":"http","name":"remote_arc_agents","url":"https://relay.example/mcp/agents","headers":[{"name":"Authorization","value":"Bearer ` + testAgentsToken + `"}]}]}}`)
	c.told(c.hears(acpWrites("message", "said long ago"), acpUpdated(`{"sessionUpdate":"tool_call","toolCallId":"old"}`)))
	loaded := `{"jsonrpc":"2.0","id":"ra:open","result":{}}`
	c.told(c.hears(loaded), loaded)
	c.wrote(`{"jsonrpc":"2.0","id":"ra:after:0","method":"session/set_config_option","params":{"sessionId":"` + acpThread + `","configId":"model","value":"a/b"}}`)
	if len(c.opened) != 0 {
		t.Fatal("it is ready before it answered everything")
	}
	set := `{"jsonrpc":"2.0","id":"ra:after:0","result":{}}`
	c.told(c.hears(set), set)
	if err := <-c.opened; err != nil {
		t.Fatal(err)
	}
	c.wrote(acpPrompt(1, "hello"))
}

func TestATurnOfAProgramIsToldInItsOwnLines(t *testing.T) {
	c := newACPTalk(t, acpArgs(nil)).open("1")
	c.say(firstID, "go")
	c.wrote(acpPrompt(1, "go"))
	c.say(blueID, "and then")
	c.wrote() // one prompt at a time

	c.told(c.hears(acpWrites("thought", "I "), acpWrites("thought", "think")), relayTaken(firstID, "next"))
	c.told(c.hears(acpWrites("message", "Let me "), acpWrites("message", "look.")), acpWrites("thought", "I think"))
	call := acpUpdated(`{"sessionUpdate":"tool_call","toolCallId":"t1","title":"bash","status":"pending"}`)
	c.told(c.hears(call), acpWrites("message", "Let me look."), call)
	running := acpUpdated(`{"sessionUpdate":"tool_call_update","toolCallId":"t1","status":"in_progress","title":"ls","rawInput":{"command":"ls"}}`)
	timed := acpUpdated(`{"sessionUpdate":"tool_call_update","toolCallId":"t1","status":"in_progress","title":"ls","_meta":{"at":2}}`)
	c.told(c.hears(running, running, timed), running)
	c.told(c.hears(
		acpUpdated(`{"sessionUpdate":"tool_call_update","toolCallId":"t1","status":"in_progress","title":"ls","rawInput":{"command":"ls"},"content":["a"]}`),
		acpUpdated(`{"sessionUpdate":"tool_call_update","toolCallId":"t1","content":["a","b"]}`),
		acpUpdated(`{"sessionUpdate":"usage_update","used":1,"size":9}`),
		acpUpdated(`{"sessionUpdate":"available_commands_update","availableCommands":[]}`),
		`{"jsonrpc":"2.0","method":"_x/noise","params":{}}`,
		`not a line of the protocol`,
	))
	c.told(c.hears(acpUpdated(`{"sessionUpdate":"tool_call_update","toolCallId":"t1","status":"completed"}`)),
		acpUpdated(`{"sessionUpdate":"tool_call_update","toolCallId":"t1","status":"completed","title":"ls","rawInput":{"command":"ls"},"content":["a","b"]}`))
	c.told(c.hears(acpUpdated(`{"sessionUpdate":"usage_update","used":2,"size":9}`), acpWrites("message", "Done.")))
	if c.s.activity.idle || c.s.activity.over {
		t.Fatal("the turn is over before the program said so")
	}
	c.told(c.hears(acpDone(1, "end_turn")),
		acpWrites("message", "Done."), acpUpdated(`{"sessionUpdate":"usage_update","used":2,"size":9}`), acpDone(1, "end_turn"))
	c.wrote(acpPrompt(2, "and then"))

	// The next turn fails.
	failed := `{"jsonrpc":"2.0","id":"ra:say:2","error":{"code":-32603,"message":"no more credit"}}`
	c.told(c.hears(failed), relayTaken(blueID, "next"), failed)
	if !c.s.activity.idle || c.s.activity.waits() {
		t.Fatal("after its last turn it is not idle")
	}
}

func TestATextIsShownAsAProgramWritesIt(t *testing.T) {
	c := newACPTalk(t, acpArgs(nil)).open("1")
	w := newWriter(t, c.m, c.s)
	c.m.Follow([]string{draftRun}, nil)
	c.m.flush(c.s, false)
	c.say(firstID, "go")
	w.wants("before it writes", "lines 0+2")
	w.prints(acpWrites("message", "One "), acpWrites("message", "two"))
	w.now()
	w.wants("as it writes", "2/0 after 3: One two")
	w.prints(acpUpdated(`{"sessionUpdate":"plan","entries":[]}`))
	c.m.flush(c.s, false)
	w.wants("once it is whole", "2/1 line 3", "lines 2+3")
}

func TestAProgramAsksThePerson(t *testing.T) {
	c := newACPTalk(t, acpArgs(nil)).open("1")
	c.say(firstID, "go")
	c.writes()
	ask := `{"jsonrpc":"2.0","id":7,"method":"session/request_permission","params":{"options":[]}}`
	c.told(c.hears(ask), relayTaken(firstID, "next"), ask)
	// Its id can be a text too, and is another one then.
	c.hears(`{"jsonrpc":"2.0","id":"7","method":"session/request_permission","params":{}}`)
	c.wrote()
	chosen := map[string]any{"outcome": map[string]any{"outcome": "selected", "optionId": "once"}}
	if err := c.input(map[string]any{"request_id": "7", "result": chosen}); err != nil {
		t.Fatal(err)
	}
	c.wrote(`{"jsonrpc":"2.0","id":7,"result":{"outcome":{"outcome":"selected","optionId":"once"}}}`)
	if err := c.input(map[string]any{"request_id": "7", "result": chosen}); err == nil {
		t.Fatal("it took a second answer")
	}
	// What nobody here answers is refused, so that it does not wait.
	c.told(c.hears(`{"jsonrpc":"2.0","id":8,"method":"fs/read_text_file","params":{"path":"/etc/passwd"}}`))
	c.wrote(`{"jsonrpc":"2.0","id":8,"error":{"code":-32601,"message":"Method not found"}}`)
	// To be stopped, it needs an answer to all it asked.
	if err := c.input(map[string]any{"interrupt": true}); err != nil {
		t.Fatal(err)
	}
	c.wrote(`{"jsonrpc":"2.0","method":"session/cancel","params":{"sessionId":"`+acpThread+`"}}`, `{"jsonrpc":"2.0","id":"7","result":{"outcome":{"outcome":"cancelled"}}}`)
	c.told(c.hears(acpDone(1, "cancelled")), acpDone(1, "cancelled"))
	if err := c.input(map[string]any{"interrupt": true}); err != nil {
		t.Fatal(err)
	}
	c.wrote() // nothing is at work

	if err := c.input(map[string]any{"call": map[string]any{"id": "m1", "method": "session/set_mode", "params": map[string]any{"modeId": "plan", "sessionId": "another"}}}); err != nil {
		t.Fatal(err)
	}
	c.wrote(`{"jsonrpc":"2.0","id":"ra:call:m1","method":"session/set_mode","params":{"modeId":"plan","sessionId":"` + acpThread + `"}}`)
	done := `{"jsonrpc":"2.0","id":"ra:call:m1","result":{}}`
	c.told(c.hears(done), done)
}

// A question that the program takes back is no longer the person's.
func TestAProgramTakesAQuestionBack(t *testing.T) {
	c := newACPTalk(t, acpArgs(nil)).open("1")
	c.say(firstID, "go")
	c.hears(`{"jsonrpc":"2.0","id":7,"method":"session/request_permission","params":{}}`)
	c.writes()
	back := `{"jsonrpc":"2.0","method":"$/cancel_request","params":{"requestId":7}}`
	c.told(c.hears(back, back), back)
	c.wrote(`{"jsonrpc":"2.0","id":7,"error":{"code":-32800,"message":"Request cancelled"}}`)
	if err := c.input(map[string]any{"request_id": "7", "result": map[string]any{}}); err == nil {
		t.Fatal("it took an answer it no longer waits for")
	}
	c.hears(`{"jsonrpc":"2.0","id":8,"method":"session/request_permission","params":{}}`, acpDone(1, "end_turn"))
	if err := c.input(map[string]any{"request_id": "8", "result": map[string]any{}}); err == nil {
		t.Fatal("it took an answer after its turn")
	}
}

// Version 2: the answer to a prompt says that it is in the conversation, more can come
// while it works, and the turn is over when it is idle.
func TestAProgramOfTheNextVersion(t *testing.T) {
	c := newACPTalk(t, acpArgs(map[string]any{"join": map[string]any{"method": "session/prompt"}})).open("2")
	c.say(firstID, "go")
	c.wrote(acpPrompt(1, "go"))
	state := func(rest string) string { return acpUpdated(`{"sessionUpdate":"state_update",` + rest + `}`) }
	idle := state(`"state":"idle","background":[]`)
	c.told(c.hears(idle), idle) // from before the message
	if c.s.activity.idle {
		t.Fatal("what it said before the message ended the turn")
	}
	in := `{"jsonrpc":"2.0","id":"ra:say:1","result":{"messageId":"u1"}}`
	c.told(c.hears(in), relayTaken(firstID, "next"), in)
	running := state(`"state":"running"`)
	c.told(c.hears(running), running)
	c.say(blueID, "also this")
	c.wrote(acpJoins(2, "session/prompt", "also this"))
	c.hears(acpWrites("message", "Sure."))
	joined := `{"jsonrpc":"2.0","id":"ra:join:2","result":{"messageId":"u2"}}`
	c.told(c.hears(joined), acpWrites("message", "Sure."), relayTaken(blueID, "current"), joined)
	over := state(`"state":"idle","stopReason":"end_turn","background":[{"type":"terminal","terminalId":"x"}]`)
	c.told(c.hears(over), over)
	if a := &c.s.activity; !a.idle || a.inTurn || a.free(2*settleFor) {
		t.Fatalf("idle %v, in a turn %v, and free while something runs in the background", a.idle, a.inTurn)
	}
	c.hears(idle)
	if !c.s.activity.free(2 * settleFor) {
		t.Fatal("it is not free with nothing left to run")
	}

	// A message it does not take in the middle of a turn begins the next.
	c.say(greenID, "more")
	c.hears(`{"jsonrpc":"2.0","id":"ra:say:3","result":{"messageId":"u3"}}`, running)
	c.say(lateID, "too late")
	c.writes()
	c.told(c.hears(`{"jsonrpc":"2.0","id":"ra:join:4","error":{"code":-32600,"message":"busy"}}`))
	c.wrote()
	c.hears(idle)
	c.wrote(acpPrompt(5, "too late"))
}

// Some of version 1 take a message during a turn in a way of their own.
func TestAMessageJoinsTheTurnOfAProgram(t *testing.T) {
	c := newACPTalk(t, acpArgs(map[string]any{"join": map[string]any{"method": "_x/steer", "needs": "_meta.steers", "joined": map[string]any{"outcome": "injected"}}}))
	c.hears(`{"jsonrpc":"2.0","id":"ra:initialize","result":{"protocolVersion":1,"_meta":{"steers":true}}}`, `{"jsonrpc":"2.0","id":"ra:open","result":{"sessionId":"`+acpThread+`"}}`)
	c.writes()
	c.say(firstID, "go")
	c.say(blueID, "also this")
	c.wrote(acpPrompt(1, "go")) // its turn has not begun
	c.told(c.hears(acpWrites("message", "Hm.")), relayTaken(firstID, "next"))
	c.wrote(acpJoins(2, "_x/steer", "also this"))
	joined := `{"jsonrpc":"2.0","id":"ra:join:2","result":{"outcome":"injected"}}`
	c.told(c.hears(joined), acpWrites("message", "Hm."), relayTaken(blueID, "current"), joined)
	// The answer that it came too late can come before the end of the turn, or after.
	c.say(greenID, "late")
	c.wrote(acpJoins(3, "_x/steer", "late"))
	c.told(c.hears(`{"jsonrpc":"2.0","id":"ra:join:3","result":{"outcome":"promptRequired"}}`))
	c.wrote()
	c.told(c.hears(acpDone(1, "end_turn")), acpDone(1, "end_turn"))
	c.wrote(acpPrompt(4, "late"))
	c.hears(acpWrites("message", "Yes."))
	c.say(lateID, "later")
	c.wrote(acpJoins(5, "_x/steer", "later"))
	c.hears(acpDone(4, "end_turn"))
	c.wrote()
	c.told(c.hears(`{"jsonrpc":"2.0","id":"ra:join:5","result":{"outcome":"promptRequired"}}`))
	c.wrote(acpPrompt(6, "later"))

	// A turn that was told no may be about to end: what is said with it waits for that.
	c.hears(acpDone(6, "end_turn"))
	c.say(firstID[:35]+"a", "go on")
	c.hears(acpWrites("message", "Well."))
	c.writes()
	if _, err := c.m.say(c.s, incoming{id: firstID[:35] + "b", text: "no, like this", later: true}); err != nil {
		t.Fatal(err)
	}
	c.wrote()
	c.hears(acpDone(7, "cancelled"))
	c.wrote(acpPrompt(8, "no, like this"))

	without := newACPTalk(t, acpArgs(map[string]any{"join": map[string]any{"method": "_x/steer", "needs": "_meta.steers"}})).open("1")
	without.say(firstID, "go")
	without.hears(acpWrites("message", "Hm."))
	without.say(blueID, "also this")
	without.wrote(acpPrompt(1, "go"))
}

func TestALongTextOfAProgramIsCut(t *testing.T) {
	c := newACPTalk(t, acpArgs(map[string]any{"longest": 1024.0})).open("1")
	c.say(firstID, "go")
	long := strings.Repeat("é", 700)
	told := c.hears(acpUpdated(`{"sessionUpdate":"tool_call","toolCallId":"t1","n":12345678901234567890,"rawInput":{"a":[` + quoted(long) + `]}}`))
	if want := acpUpdated(`{"sessionUpdate":"tool_call","toolCallId":"t1","n":12345678901234567890,"rawInput":{"a":["` + long[:1024] + `\n[376 more bytes]"]}}`); len(told) != 2 || !sameLines(told[1:], []string{want}) || !strings.Contains(told[1], "12345678901234567890") {
		t.Fatalf("the Relay was told %q", told)
	}
	c.hears(acpWrites("message", strings.Repeat("y", 1034)))
	c.told(c.hears(acpWrites("thought", "x")), acpWrites("message", strings.Repeat("y", 1024)+"\n[10 more bytes]"))
	c.hears(acpUpdated(`{"sessionUpdate":"plan"}`))
	// So is a reply that goes on and on, into lines that follow each other.
	pieces := []string{}
	for range 5 {
		pieces = append(pieces, acpWrites("message", strings.Repeat("x", 400)))
	}
	c.told(append(c.hears(pieces...), c.hears(acpDone(1, "end_turn"))...),
		acpWrites("message", strings.Repeat("x", 800)), acpWrites("message", strings.Repeat("x", 800)), acpWrites("message", strings.Repeat("x", 400)), acpDone(1, "end_turn"))
}

// Without the names of what comes again and again, every line goes out as it is.
func TestTheRelaySaysWhatIsPutTogether(t *testing.T) {
	c := newACPTalk(t, acpArgs(map[string]any{"text": nil, "latest": nil, "drop": nil})).open("1")
	lines := []string{acpWrites("message", "One "), acpWrites("message", "two"),
		acpUpdated(`{"sessionUpdate":"usage_update","used":1}`), acpUpdated(`{"sessionUpdate":"usage_update","used":1}`), acpUpdated(`{"sessionUpdate":"available_commands_update"}`)}
	if told := c.hears(lines...); !slices.Equal(told, lines) {
		t.Fatalf("the Relay was told %q", told)
	}
}

func TestWhyAProgramDidNotOpenIsForTheRelayToRead(t *testing.T) {
	read := func(err error) (failure acpFailure) {
		t.Helper()
		said, ok := strings.CutPrefix(err.Error(), "AGENT_SESSION_ACP: ")
		if !ok || json.Unmarshal([]byte(said), &failure) != nil {
			t.Fatalf("the Relay cannot read %q", err)
		}
		return failure
	}
	c := newACPTalk(t, acpArgs(nil))
	c.hears(`{"jsonrpc":"2.0","id":"ra:initialize","result":{"protocolVersion":1,"authMethods":[{"id":"login"}]}}`,
		`{"jsonrpc":"2.0","id":"ra:open","error":{"code":-32000,"message":"Authentication required","data":"no method"}}`)
	c.s.stderr = "last words"
	got := read(c.s.speaker.(*acp).refused(<-c.opened, c.s))
	if got.Step != "open" || got.Method != "session/new" || got.Code != -32000 || got.Message != "Authentication required" || string(got.Data) != `"no method"` || string(got.AuthMethods) != `[{"id":"login"}]` || got.Stderr != "last words" || got.ExitCode != nil {
		t.Fatalf("%+v", got)
	}

	c = newACPTalk(t, acpArgs(map[string]any{"open": []any{map[string]any{"method": "session/resume", "needs": "resume"}}}))
	c.hears(`{"jsonrpc":"2.0","id":"ra:initialize","result":{"protocolVersion":1}}`)
	if got = read(c.s.speaker.(*acp).refused(<-c.opened, c.s)); got.Step != "open" || got.AuthMethods != nil {
		t.Fatalf("%+v", got)
	}

	c = newACPTalk(t, acpArgs(nil))
	c.s.exited, c.s.exitCode = true, 2
	if got = read(c.s.speaker.(*acp).refused(errors.New("it ended"), c.s)); got.Step != "initialize" || got.ExitCode == nil || *got.ExitCode != 2 {
		t.Fatalf("%+v", got)
	}

	m := New() // the real one, which looks for the program
	args := acpArgs(nil)
	args["run"].(map[string]any)["program"] = "no-such-program-here"
	_, err := m.acpStart(args, "/work", protocol.Policy{})
	if err == nil {
		t.Fatal("it found a program that is not there")
	}
	if got = read(err); got.Step != "find" {
		t.Fatalf("%+v", got)
	}
}

// A question can wait for the morning, and not for ever; meanwhile the session makes room
// for no other.
func TestAProgramWaitsForItsAnswer(t *testing.T) {
	c := newACPTalk(t, acpArgs(nil)).open("1")
	c.say(firstID, "go")
	c.hears(`{"jsonrpc":"2.0","id":7,"method":"session/request_permission","params":{}}`)
	asked := c.s.lastActive
	if c.s.unusedLocked(asked.Add(busyLimit-time.Minute)) || c.s.activity.free(busyLimit) {
		t.Fatal("it is ended while it waits for the person")
	}
	if !c.s.unusedLocked(asked.Add(busyLimit + time.Minute)) {
		t.Fatal("it waits for ever")
	}
}
