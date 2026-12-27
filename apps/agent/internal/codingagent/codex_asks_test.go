package codingagent

import (
	"strings"
	"testing"
)

// Codex's questions reach the person as Claude Code's do.
func TestCodexAsksThePerson(t *testing.T) {
	c := newCodexTalk(t, "0.180.0", map[string]any{"ask": true}).open()
	c.say(firstID, "hello")
	c.hears(codexBegins("t1"), codexRepeats("u1", `"`+firstID+`"`, "hello"))
	c.writes()
	answer := func(id string, args map[string]any) (sent []map[string]any) {
		t.Helper()
		args["request_id"] = id
		if err := c.m.tell(c.s, func() ([]any, error) { return c.s.speaker.answer(args) }); err != nil {
			t.Fatal(err)
		}
		return c.writes()
	}
	is := func(what string, got any, want string) {
		t.Helper()
		if line := jsonLine(got); !sameLines([]string{line}, []string{want}) {
			t.Fatalf("%s: %s, want %s", what, line, want)
		}
	}
	allow, always := map[string]any{"behavior": "allow"}, map[string]any{"behavior": "allow", "updated_permissions": []any{map[string]any{"type": "addRules"}}}

	c.told(c.hears(`{"id":0,"method":"item/commandExecution/requestApproval","params":{"#","turnId":"t1","itemId":"c1","reason":"to install","command":"npm install"}}`),
		`{"type":"control_request","request_id":"0","request":{"subtype":"can_use_tool","tool_name":"Bash","tool_use_id":"c1","input":{"command":"npm install","description":"to install"}}}`)
	if c.s.activity.free(settleFor * 1000) {
		t.Fatal("a session that waits for the person would be ended")
	}
	is("a command allowed", answer("0", allow), `[{"id":0,"result":{"decision":"accept"}}]`)
	if _, err := c.s.speaker.answer(map[string]any{"request_id": "0", "behavior": "allow"}); err == nil {
		t.Fatal("answered twice")
	}

	c.hears(`{"method":"item/started","params":{"item":{"type":"fileChange","id":"f1","status":"inProgress","changes":[{"path":"/etc/a"},{"path":"/etc/b"}]},"#"}}`)
	c.told(c.hears(`{"id":1,"method":"item/fileChange/requestApproval","params":{"#","turnId":"t1","itemId":"f1","reason":null}}`),
		`{"type":"control_request","request_id":"1","request":{"subtype":"can_use_tool","tool_name":"Edit","tool_use_id":"f1","input":{"file_path":"/etc/a, /etc/b"}}}`)
	is("edits allowed for the session", answer("1", always), `[{"id":1,"result":{"decision":"acceptForSession"}}]`)

	// A tool of a server: Codex names it in the question, or only in the step.
	tool := `{"type":"control_request","request_id":"2","request":{"subtype":"can_use_tool","tool_name":"mcp__docs__send","input":{"to":"Alex"}}}`
	c.told(c.hears(`{"id":2,"method":"mcpServer/elicitation/request","params":{"#","turnId":"t1","serverName":"docs","mode":"form","_meta":{"codex_approval_kind":"mcp_tool_call","tool_name":"send","tool_params":{"to":"Alex"}},"message":"Allow?"}}`), tool)
	is("a tool allowed", answer("2", allow), `[{"id":2,"result":{"action":"accept","content":{}}}]`)
	c.hears(`{"method":"item/started","params":{"item":{"type":"mcpToolCall","id":"p1","server":"docs","tool":"send","status":"inProgress"},"#"}}`)
	c.told(c.hears(`{"id":2,"method":"mcpServer/elicitation/request","params":{"#","turnId":"t1","serverName":"docs","mode":"form","_meta":{"codex_approval_kind":"mcp_tool_call","tool_params":{"to":"Alex"}},"message":"Allow?"}}`), tool)
	is("a tool allowed for the session", answer("2", always), `[{"id":2,"result":{"action":"accept","content":{},"_meta":{"persist":"session"}}}]`)
	c.hears(`{"id":3,"method":"mcpServer/elicitation/request","params":{"#","serverName":"docs","_meta":{"codex_approval_kind":"mcp_tool_call","tool_name":"send"}}}`)
	is("a tool refused", answer("3", map[string]any{"behavior": "deny"}), `[{"id":3,"result":{"action":"decline"}}]`)

	// A refusal has no room for the person's words, so they join the turn, and
	// never begin one of their own.
	c.hears(`{"id":4,"method":"item/commandExecution/requestApproval","params":{"#","turnId":"t1","itemId":"c2","command":"rm -r x"}}`)
	sent := answer("4", map[string]any{"behavior": "deny", "deny_message": "keep x"})
	is("a command refused", sent[:1], `[{"id":4,"result":{"decision":"decline"}}]`)
	if len(sent) != 2 || sent[1]["method"] != "turn/steer" || !strings.Contains(jsonLine(sent[1]), `"text":"keep x"`) {
		t.Fatalf("the person's words: %v", sent)
	}

	// Nobody here can answer these, and Codex would wait for ever.
	for ask, want := range map[string]string{
		`"mcpServer/elicitation/request","params":{"#","serverName":"docs","mode":"form","message":"Your name?"}`: `{"id":9,"result":{"action":"decline"}}`,
		`"item/permissions/requestApproval","params":{"#","permissions":{"network":{}}}`:                          `{"id":9,"result":{"permissions":{},"scope":"turn"}}`,
		`"item/tool/requestUserInput","params":{"#","questions":[]}`:                                              `{"id":9,"result":{"answers":{}}}`,

		// One that Codex adds later.
		`"something/new","params":{"#"}`: `{"id":9,"error":{"code":-32601,"message":"RemoteArc does not answer this."}}`,
	} {
		c.told(c.hears(`{"id":9,"method":` + ask + `}`))
		is(ask, c.writes()[0], want)
	}

	// A question that is over is taken back, whether Codex says so or the turn ends.
	c.hears(`{"id":5,"method":"item/commandExecution/requestApproval","params":{"#","itemId":"c3","command":"a"}}`,
		`{"id":6,"method":"item/commandExecution/requestApproval","params":{"#","itemId":"c4","command":"b"}}`)
	c.told(c.hears(`{"method":"serverRequest/resolved","params":{"#","requestId":5}}`), `{"type":"control_cancel_request","request_id":"5"}`)
	c.told(c.hears(codexEnds("t1", "interrupted", ""), `{"method":"serverRequest/resolved","params":{"#","requestId":6}}`),
		`{"type":"control_cancel_request","request_id":"6"}`, relayStop)
	c.wrote() // "keep x" was for that turn
}
