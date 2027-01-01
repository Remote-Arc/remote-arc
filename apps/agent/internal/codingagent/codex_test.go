package codingagent

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

const codexThread = "01a2b4c7-530f-79b1-9e36-6cabfe868db7"

// codexTalk is a session spoken to as if by Codex: the lines it hears are those
// Codex 0.180.0 prints, without what nobody here reads.
type codexTalk struct {
	t       *testing.T
	m       *Manager
	s       *session
	in      *written
	version string
}

func newCodexTalk(t *testing.T, version string, args map[string]any) *codexTalk {
	t.Helper()
	m := New()
	all := map[string]any{"mode": "workspace-write"}
	for key, value := range args {
		all[key] = value
	}
	start, err := m.codexStart(all, "/work")
	if err != nil {
		t.Fatal(err)
	}
	c := &codexTalk{t: t, m: m, s: &session{}, in: &written{}, version: version}
	// Nothing goes to the Relay by a timer, however slow the machine is.
	m.pace, c.s.pushedAt = time.Hour, time.Now()
	c.s.stdin, c.s.speaker = c.in, start.speaker(&c.s.activity)
	if err := m.write(c.s, c.s.speaker.opening()...); err != nil {
		t.Fatal(err)
	}
	return c
}

// open lets Codex answer until its conversation is there.
func (c *codexTalk) open() *codexTalk {
	c.t.Helper()
	c.hears(`{"id":1,"result":{"userAgent":"remote_arc/` + c.version + ` (Ubuntu 24.4.0; x86_64) linux (remote_arc; 1)"}}`)
	c.hears(`{"id":2,"result":{"thread":{"id":"` + codexThread + `"}}}`)
	c.writes()
	return c
}

// hears returns what the Relay is told for these lines, `#` standing for the
// conversation they are about.
func (c *codexTalk) hears(lines ...string) (told []string) {
	before := len(c.s.lines)
	text := strings.ReplaceAll(strings.Join(lines, "\n"), `"#"`, `"threadId":"`+codexThread+`"`)
	c.m.readOut(c.s, strings.NewReader(text+"\n"))
	return append(told, c.s.lines[before:]...)
}

// writes returns what Codex was sent since the last call.
func (c *codexTalk) writes() (sent []map[string]any) {
	for _, line := range strings.Split(strings.TrimSpace(c.in.String()), "\n") {
		if line != "" {
			value := map[string]any{}
			json.Unmarshal([]byte(line), &value)
			sent = append(sent, value)
		}
	}
	c.in.Reset()
	return sent
}

// wrote checks what Codex was sent: each method, and the words in it.
func (c *codexTalk) wrote(want ...string) {
	c.t.Helper()
	got := []string{}
	for _, sent := range c.writes() {
		what := str(sent, "method")
		params, _ := sent["params"].(map[string]any)
		if input, ok := params["input"].([]any); ok {
			for _, part := range input {
				what += " " + str(part.(map[string]any), "text")
			}
			if len(input) == 0 {
				what += " (no words)"
			}
		}
		got = append(got, what)
	}
	if !slices.Equal(got, append([]string{}, want...)) {
		c.t.Fatalf("Codex was sent %q, want %q", got, want)
	}
}

func (c *codexTalk) say(id, text string) {
	c.t.Helper()
	if state, err := c.m.say(c.s, incoming{id: id, text: text}); err != nil || state != messageWaiting {
		c.t.Fatalf("%s: %s %v", text, state, err)
	}
}

func (c *codexTalk) told(got []string, want ...string) {
	c.t.Helper()
	if !sameLines(got, want) {
		c.t.Fatalf("the Relay was told\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// sameLines compares JSON lines by what they say.
func sameLines(got, want []string) bool {
	return slices.EqualFunc(got, want, func(a, b string) bool {
		var x, y any
		return json.Unmarshal([]byte(a), &x) == nil && json.Unmarshal([]byte(b), &y) == nil && begunNow(x) && reflect.DeepEqual(x, y)
	})
}

// begunNow takes the time from an item that begins, and reports whether it was right.
func begunNow(line any) bool {
	event, _ := line.(map[string]any)
	item, _ := event["item"].(map[string]any)
	if event["type"] != "item.started" {
		return item["started_at_ms"] == nil
	}
	at, _ := item["started_at_ms"].(float64)
	delete(item, "started_at_ms")
	return time.Since(time.UnixMilli(int64(at))).Abs() < time.Minute
}

func codexBegins(turn string) string {
	return `{"method":"turn/started","params":{"#","turn":{"id":"` + turn + `","status":"inProgress"}}}`
}

func codexRepeats(item, client, text string) string {
	line := `{"item":{"type":"userMessage","id":"` + item + `","clientId":` + client + `,"content":[{"type":"text","text":"` + text + `"}]},"#"}`
	return `{"method":"item/started","params":` + line + `}` + "\n" + `{"method":"item/completed","params":` + line + `}`
}

func codexSays(text string) string {
	line := `{"item":{"type":"agentMessage","id":"m-` + text + `","text":"` + text + `"},"#"}`
	return `{"method":"item/started","params":` + line + `}` + "\n" + `{"method":"item/completed","params":` + line + `}`
}

func codexEnds(turn, status, message string) string {
	problem := "null"
	if message != "" {
		problem = `{"message":"` + message + `","codexErrorInfo":"usageLimitExceeded"}`
	}
	return `{"method":"turn/completed","params":{"#","turn":{"id":"` + turn + `","status":"` + status + `","error":` + problem + `}}}`
}

func relayTaken(id, turn string) string {
	return `{"type":"remote_arc","subtype":"message","message_id":"` + id + `","state":"taken","turn":"` + turn + `"}`
}

func relaySays(text string) string {
	return `{"type":"item.completed","item":{"id":"m-` + text + `","type":"agent_message","text":"` + text + `"}}`
}

const (
	codexUsage = `{"method":"thread/tokenUsage/updated","params":{"#","tokenUsage":{"total":{"totalTokens":217,"inputTokens":203,"cachedInputTokens":100,"outputTokens":14,"reasoningOutputTokens":4},"last":{"totalTokens":109,"inputTokens":102,"cachedInputTokens":50,"outputTokens":7,"reasoningOutputTokens":2}}}}`
	relayDone  = `{"type":"turn.completed","usage":{"input_tokens":203,"cached_input_tokens":100,"output_tokens":14,"reasoning_output_tokens":4}}`
	relayStop  = `{"type":"turn.failed","error":{"message":"The turn was stopped."}}`
)

// All that belongs to one session is said over stdin: a token on the command
// line or in a variable could be read by others.
func TestCodexIsOpenedWithTheRunsSettings(t *testing.T) {
	token := "rata.abc." + strings.Repeat("x", 43)
	desktop := "radt.abc." + strings.Repeat("y", 43)
	c := newCodexTalk(t, "0.180.0", map[string]any{"model": "gpt-6", "effort": "ultra", "ask": true,
		"desktop": map[string]any{"url": "https://relay.example/mcp/agent-desktop", "token": desktop},
		"servers": []any{map[string]any{"name": "remote_arc_agents", "url": "https://relay.example/mcp/agents", "token": token, "allow": []any{"look"}}}})
	c.say(firstID, "hello")
	c.wrote("initialize")
	c.told(c.hears(`{"id":1,"result":{"userAgent":"remote_arc/0.180.0 (Ubuntu)"}}`))
	sent := c.writes()
	if len(sent) != 2 || sent[0]["method"] != "initialized" || sent[1]["method"] != "thread/start" {
		t.Fatalf("%v", sent)
	}
	want := `{"cwd":"/work","sandbox":"workspace-write","approvalPolicy":"on-request","model":"gpt-6","config":{
		"model_reasoning_effort":"ultra",
		"mcp_servers.remote_arc_desktop.url":"https://relay.example/mcp/agent-desktop",
		"mcp_servers.remote_arc_desktop.http_headers":{"Authorization":"Bearer ` + desktop + `"},
		"mcp_servers.remote_arc_desktop.tools.desktop_snapshot.approval_mode":"approve",
		"mcp_servers.remote_arc_desktop.tools.desktop_act.approval_mode":"approve",
		"mcp_servers.remote_arc_agents.url":"https://relay.example/mcp/agents",
		"mcp_servers.remote_arc_agents.http_headers":{"Authorization":"Bearer ` + token + `"},
		"mcp_servers.remote_arc_agents.tools.look.approval_mode":"approve"}}`
	if got := jsonLine(sent[1]["params"]); !sameLines([]string{got}, []string{want}) {
		t.Fatalf("opened with %s", got)
	}
	c.told(c.hears(`{"id":2,"result":{"thread":{"id":"`+codexThread+`"}}}`), `{"type":"thread.started","thread_id":"`+codexThread+`"}`)
	c.wrote("turn/start hello") // what waited for it goes in

	c = newCodexTalk(t, "0.180.0", map[string]any{"session_ref": codexThread, "resume": true, "mode": "read-only"})
	c.writes()
	c.hears(`{"id":1,"result":{"userAgent":"remote_arc/0.180.0 (Ubuntu)"}}`)
	sent = c.writes()
	want = `{"cwd":"/work","sandbox":"read-only","approvalPolicy":"never","config":{},"threadId":"` + codexThread + `","excludeTurns":true}`
	if got := jsonLine(sent[1]["params"]); sent[1]["method"] != "thread/resume" || !sameLines([]string{got}, []string{want}) {
		t.Fatalf("went on with %v %s", sent[1]["method"], got)
	}

	for name, args := range map[string]map[string]any{
		"a mode of Claude Code":        {"mode": "acceptEdits"},
		"no conversation to go on":     {"resume": true},
		"a conversation of no kind":    {"session_ref": "../x"},
		"an unknown effort":            {"effort": "huge"},
		"an account that is a path":    {"account": "../x"},
		"a server that is not ours":    {"servers": []any{map[string]any{"name": "other", "url": "https://relay.example/mcp/agents", "token": token, "allow": []any{}}}},
		"a server at another address":  {"servers": []any{map[string]any{"name": "remote_arc_agents", "url": "https://relay.example/other", "token": token, "allow": []any{}}}},
		"a tool that is not a name":    {"servers": []any{map[string]any{"name": "remote_arc_agents", "url": "https://relay.example/mcp/agents", "token": token, "allow": []any{"a.b"}}}},
		"a desktop without its secret": {"desktop": map[string]any{"url": "https://relay.example/mcp/agent-desktop"}},
	} {
		all := map[string]any{"mode": "workspace-write"}
		for key, value := range args {
			all[key] = value
		}
		if _, err := New().codexStart(all, "/work"); err == nil {
			t.Errorf("Codex was started with %s", name)
		}
	}
}

// What Codex does is told in the words of `codex exec --json`, which the Relay
// reads already (agent-events.ts).
func TestCodexsStepsAreToldAsExecPrintsThem(t *testing.T) {
	c := newCodexTalk(t, "0.180.0", nil).open()
	c.say(firstID, "hello")
	c.told(c.hears(codexBegins("t1")))
	c.told(c.hears(codexRepeats("u1", `"`+firstID+`"`, "hello")), relayTaken(firstID, "next"))
	step := func(event, item string) string {
		return `{"method":"item/` + event + `","params":{"item":` + item + `,"#"}}`
	}
	c.told(c.hears(
		step("started", `{"type":"reasoning","id":"r1"}`),
		step("completed", `{"type":"reasoning","id":"r1","summary":["**Look**\n\nFirst.","**Do**"],"content":["all it thought"]}`),
		step("started", `{"type":"reasoning","id":"r2"}`),
		step("completed", `{"type":"reasoning","id":"r2","summary":[],"content":["nor this"]}`),
		step("started", `{"type":"commandExecution","id":"c1","command":"/bin/bash -lc 'npm test'","status":"inProgress","aggregatedOutput":null,"exitCode":null}`),
		`{"method":"item/commandExecution/outputDelta","params":{"#","itemId":"c1","delta":"oops"}}`,
		step("completed", `{"type":"commandExecution","id":"c1","command":"/bin/bash -lc 'npm test'","status":"failed","aggregatedOutput":"oops\n","exitCode":3}`),
		step("started", `{"type":"fileChange","id":"f1","status":"inProgress","changes":[{"path":"/work/a.txt","kind":{"type":"add"},"diff":"hello"},{"path":"/work/b.txt","kind":{"type":"delete"},"diff":""}]}`),
		step("completed", `{"type":"fileChange","id":"f1","status":"completed","changes":[{"path":"/work/a.txt","kind":{"type":"add"},"diff":"hello"}]}`),
		step("completed", `{"type":"mcpToolCall","id":"p1","server":"docs","tool":"find","status":"completed","arguments":{"q":"x"},"durationMs":120,"result":{"content":[{"type":"image","data":"AAAA"},{"type":"text","text":"2 pages"}]}}`),
		step("completed", `{"type":"webSearch","id":"w1","query":"go 1.30"}`),
		`{"method":"turn/plan/updated","params":{"#","turnId":"t1","plan":[{"step":"look","status":"completed"},{"step":"do","status":"inProgress"}]}}`,
	),
		`{"type":"item.completed","item":{"id":"r1","type":"reasoning","summary":"**Look**\n\nFirst.\n\n**Do**"}}`,
		`{"type":"item.started","item":{"id":"c1","type":"command_execution","command":"/bin/bash -lc 'npm test'","aggregated_output":"","exit_code":null,"status":"in_progress"}}`,
		`{"type":"item.completed","item":{"id":"c1","type":"command_execution","command":"/bin/bash -lc 'npm test'","aggregated_output":"oops\n","exit_code":3,"status":"failed"}}`,
		`{"type":"item.started","item":{"id":"f1","type":"file_change","changes":[{"path":"/work/a.txt","kind":"add","added":1,"removed":0},{"path":"/work/b.txt","kind":"delete","added":0,"removed":0}],"status":"in_progress"}}`,
		`{"type":"item.completed","item":{"id":"f1","type":"file_change","changes":[{"path":"/work/a.txt","kind":"add","added":1,"removed":0}],"status":"completed"}}`,
		`{"type":"item.completed","item":{"id":"p1","type":"mcp_tool_call","server":"docs","tool":"find","status":"completed","arguments":{"q":"x"},"result":{"content":[{"type":"text","text":"2 pages"}]},"duration_ms":120}}`,
		`{"type":"item.completed","item":{"id":"w1","type":"web_search","query":"go 1.30"}}`,
		`{"type":"item.updated","item":{"id":"plan-t1","type":"todo_list","items":[{"text":"look","completed":true,"status":"completed"},{"text":"do","completed":false,"status":"in_progress"}]}}`,
	)
	// An agent that Codex started has a conversation of its own.
	c.told(c.hears(`{"method":"item/completed","params":{"threadId":"other","item":{"type":"agentMessage","id":"m9","text":"not ours"}}}`,
		`{"method":"turn/completed","params":{"threadId":"other","turn":{"id":"t9","status":"completed"}}}`, "not JSON"))
	if c.s.activity.free(settleFor) {
		t.Fatal("a turn at work counts as idle")
	}
	c.told(c.hears(codexUsage, codexSays("done"), codexEnds("t1", "completed", "")), relaySays("done"), relayDone)
	if !c.s.activity.free(settleFor) {
		t.Fatal("a turn that is over still counts as at work")
	}

	// A command it left running keeps the session, until it ends by itself.
	c.say("", "leave one")
	c.hears(codexBegins("t2"), codexRepeats("u2", "null", "leave one"), step("started", `{"type":"commandExecution","id":"c2","command":"sleep 60","status":"inProgress"}`), codexEnds("t2", "completed", ""))
	if c.s.activity.free(settleFor * 100) {
		t.Fatal("a session with a command that runs would be ended")
	}
	c.hears(step("completed", `{"type":"commandExecution","id":"c2","command":"sleep 60","status":"completed","exitCode":0}`))
	if !c.s.activity.free(takenUpWithin) {
		t.Fatal("the command is over")
	}
}

func TestAMessageJoinsCodexsTurn(t *testing.T) {
	c := newCodexTalk(t, "0.180.0", nil).open()
	c.say(firstID, "hello")
	c.wrote("turn/start hello")
	c.say(blueID, "blue") // before the turn has begun
	c.wrote()
	c.hears(codexBegins("t1"), codexRepeats("u1", `"`+firstID+`"`, "hello"))
	steer := c.writes()
	if len(steer) != 1 || steer[0]["method"] != "turn/steer" || steer[0]["params"].(map[string]any)["expectedTurnId"] != "t1" ||
		steer[0]["params"].(map[string]any)["clientUserMessageId"] != blueID || steer[0]["params"].(map[string]any)["threadId"] != codexThread {
		t.Fatalf("%v", steer)
	}
	c.say(greenID, "green")
	c.wrote("turn/steer green")
	// Words that are not from here, such as a skill's, say nothing of ours.
	c.told(c.hears(codexRepeats("u9", "null", "from elsewhere"), codexSays("zero")), relaySays("zero"))
	// It is read once Codex goes on after it, not when it is only noted down.
	c.told(c.hears(codexRepeats("u2", `"`+blueID+`"`, "blue")))
	c.told(c.hears(codexSays("one")), relayTaken(blueID, "current"), relaySays("one"))
	c.told(c.hears(codexRepeats("u3", `"`+greenID+`"`, "green"), codexSays("two"), codexUsage, codexEnds("t1", "completed", "")),
		relayTaken(greenID, "current"), relaySays("two"), relayDone)
	c.wrote()
}

// A message that comes as the turn ends is refused, and begins the next turn.
// A turn that is stopped forgets what it did not read. Neither is lost, and
// neither goes in twice.
func TestAMessageCodexsTurnDidNotReadBeginsTheNext(t *testing.T) {
	begin := func() *codexTalk {
		c := newCodexTalk(t, "0.180.0", nil).open()
		c.say(firstID, "hello")
		c.hears(codexBegins("t1"), codexRepeats("u1", `"`+firstID+`"`, "hello"))
		c.say(blueID, "blue") // request 4, after 1, 2 and the first message
		c.wrote("turn/start hello", "turn/steer blue")
		return c
	}
	refused := `{"id":4,"error":{"code":-32600,"message":"no active turn to steer"}}`
	next := func(c *codexTalk) {
		c.t.Helper()
		c.wrote("turn/start blue")
		c.told(c.hears(refused)) // an answer that comes late changes nothing
		c.wrote()
		c.told(c.hears(codexBegins("t2"), codexRepeats("u2", `"`+blueID+`"`, "blue"), codexSays("done"), codexUsage, codexEnds("t2", "completed", "")),
			relayTaken(blueID, "next"), relaySays("done"), relayDone)
		c.wrote()
	}

	c := begin()
	c.told(c.hears(codexUsage, codexEnds("t1", "completed", "")), relayDone)
	next(c)

	c = begin()
	c.told(c.hears(refused))
	c.wrote() // the turn takes no message, so it waits for its end
	c.told(c.hears(codexUsage, codexEnds("t1", "completed", "")), relayDone)
	next(c)

	c = begin()
	if err := c.m.tell(c.s, func() ([]any, error) { return c.s.speaker.interrupt(), nil }); err != nil {
		t.Fatal(err)
	}
	c.wrote("turn/interrupt")
	c.told(c.hears(codexEnds("t1", "interrupted", "")), relayStop)
	next(c)
	if c.s.speaker.interrupt() != nil {
		t.Fatal("something was stopped with no turn at work")
	}
}

// From 0.135.0 to 0.160.0 Codex can put a message in the conversation as the
// turn ends and not answer it. It is not sent again: Codex goes on from there.
func TestCodexGoesOnFromAMessageItOnlyNotedDown(t *testing.T) {
	c := newCodexTalk(t, "0.150.0", nil).open()
	c.say(firstID, "hello")
	c.hears(codexBegins("t1"), codexRepeats("u1", "null", "hello"))
	c.say(blueID, "blue")
	c.writes()
	c.told(c.hears(codexSays("done"), codexRepeats("u2", "null", "blue"), codexUsage, codexEnds("t1", "completed", "")), relaySays("done"), relayDone)
	c.say(greenID, "green")
	c.wrote("turn/start (no words)")
	c.told(c.hears(codexBegins("t2")), relayTaken(blueID, "next"))
	c.wrote("turn/steer green")
	c.told(c.hears(codexSays("more"), codexEnds("t2", "completed", "")), relaySays("more"), relayDone)
	c.wrote("turn/start green")

	// It repeats each message twice, and without ids that is still only one.
	c = newCodexTalk(t, "0.150.0", nil).open()
	c.say(firstID, "hello")
	c.hears(codexBegins("t1"), codexRepeats("u1", "null", "hello"))
	c.say(blueID, "blue")
	c.say(greenID, "green")
	c.writes()
	c.told(c.hears(codexRepeats("u2", "null", "blue"), codexSays("done"), codexUsage, codexEnds("t1", "completed", "")),
		relayTaken(blueID, "current"), relaySays("done"), relayDone)
	c.wrote("turn/start green")
}

// Before 0.135.0 a message during a turn is unsure to arrive once, so it waits
// for the end of the turn. Those versions repeat messages without their ids.
func TestAnOlderCodexIsToldWhenItsTurnIsOver(t *testing.T) {
	for _, version := range []string{"0.80.0", "0.99.0", "0.134.2"} {
		c := newCodexTalk(t, version, nil).open()
		c.say(firstID, "hello")
		c.say(blueID, "blue")
		c.say(greenID, "green")
		c.wrote("turn/start hello")
		for i, name := range []string{"blue", "green", ""} {
			turn, id := fmt.Sprint(i), []string{firstID, blueID, greenID}[i]
			c.told(c.hears(codexBegins(turn), codexRepeats("u"+turn, "null", "x"), codexUsage, codexEnds(turn, "completed", "")), relayTaken(id, "next"), relayDone)
			if name == "" {
				c.wrote()
			} else {
				c.wrote("turn/start " + name)
			}
		}
	}
	for _, version := range []string{"0.135.0", "0.180.0", "1.0.0", "10.99.0"} {
		if codexNoSteer.MatchString("remote_arc/" + version + " (Ubuntu)") {
			t.Errorf("%s takes messages during a turn", version)
		}
	}
}

// A Codex that ends a turn without repeating what began it did read it, except
// when the turn was stopped.
func TestWhatBeganATurnIsSentAgainOnlyWhenItWasStopped(t *testing.T) {
	c := newCodexTalk(t, "0.180.0", nil).open()
	c.say(firstID, "hello")
	c.told(c.hears(codexBegins("t1"), codexEnds("t1", "interrupted", "")), relayStop)
	c.wrote("turn/start hello", "turn/start hello")
	c.told(c.hears(codexBegins("t2"), codexUsage, codexEnds("t2", "completed", "")), relayTaken(firstID, "next"), relayDone)
	c.wrote()
}

// A turn that fails, as at a usage limit, has read what began it: sent again,
// it would fail again without end.
func TestAFailedCodexTurnIsNotSentAgain(t *testing.T) {
	c := newCodexTalk(t, "0.180.0", nil).open()
	failed := `{"type":"turn.failed","error":{"message":"You have hit your usage limit."}}`
	c.say(firstID, "hello")
	c.told(c.hears(codexBegins("t1"), `{"method":"error","params":{"#","error":{"message":"You have hit your usage limit."},"willRetry":false}}`,
		codexEnds("t1", "failed", "You have hit your usage limit.")), relayTaken(firstID, "next"), failed)
	c.wrote("turn/start hello")

	c.say(blueID, "blue") // and one no turn begins with at all
	c.told(c.hears(`{"id":4,"error":{"code":-32600,"message":"You have hit your usage limit."}}`), relayTaken(blueID, "next"), failed)
	c.wrote("turn/start blue")
	if !c.s.activity.free(settleFor) {
		t.Fatal("the session still counts as at work")
	}
}

// How full the context is goes with the turn's usage, from Codex's own report
// (testdata/codex-0.180.0-subagent.jsonl); one without a window says nothing of it.
func TestCodexSaysHowFullItsContextIs(t *testing.T) {
	c := newCodexTalk(t, "0.180.0", nil).open()
	c.say(firstID, "hello")
	c.hears(codexBegins("t1"), codexRepeats("u1", `"`+firstID+`"`, "hello"))
	usage := `{"method":"thread/tokenUsage/updated","params":{"#","tokenUsage":{"total":{"totalTokens":10440,"inputTokens":9900,"cachedInputTokens":0,"cacheWriteInputTokens":0,"outputTokens":540,"reasoningOutputTokens":360},"last":{"totalTokens":4380,"inputTokens":4200,"cachedInputTokens":0,"cacheWriteInputTokens":0,"outputTokens":180,"reasoningOutputTokens":120},"modelContextWindow":258400}}}`
	c.told(c.hears(usage, codexEnds("t1", "completed", "")),
		`{"type":"turn.completed","usage":{"context_tokens":4380,"context_window":258400,"input_tokens":9900,"cached_input_tokens":0,"output_tokens":540,"reasoning_output_tokens":360}}`)
}
