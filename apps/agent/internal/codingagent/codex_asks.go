package codingagent

import (
	"encoding/json"
	"errors"
	"strings"
)

// codexAsk is a question Codex waits on, with what each answer is in its words.
type codexAsk struct {
	id                      json.RawMessage
	allow, always, declined any
}

type codexQuestion struct {
	ItemID  string `json:"itemId"`
	TurnID  string `json:"turnId"`
	Reason  string `json:"reason"`
	Command string `json:"command"`
	Server  string `json:"serverName"`
	Meta    struct {
		Kind   string         `json:"codex_approval_kind"`
		Tool   string         `json:"tool_name"`
		Params map[string]any `json:"tool_params"`
	} `json:"_meta"`
}

// asked passes a question on to the person in the words Claude Code uses
// (`can_use_tool`), so the Relay shows the same card. What nobody here can
// answer is refused at once: Codex would wait forever.
func (c *codex) asked(event codexLine) ([]string, []any) {
	var q codexQuestion
	_ = json.Unmarshal(event.Params, &q)
	ask := codexAsk{event.ID, map[string]any{"decision": "accept"}, map[string]any{"decision": "acceptForSession"}, map[string]any{"decision": "decline"}}
	item := c.items[q.ItemID]
	var tool string
	input := map[string]any{}
	switch event.Method {
	case "item/commandExecution/requestApproval":
		if tool = "Bash"; q.Command == "" {
			q.Command = str(item, "command")
		}
		input["command"] = q.Command
	case "item/fileChange/requestApproval":
		paths := []string{}
		for _, change := range codexChanges(item) {
			paths = append(paths, str(change, "path"))
		}
		tool, input["file_path"] = "Edit", strings.Join(paths, ", ")
	case "mcpServer/elicitation/request":
		ask.declined = map[string]any{"action": "decline"}
		if q.Meta.Kind != "mcp_tool_call" {
			return nil, []any{codexReply(ask.id, ask.declined)}
		}
		ask.allow = map[string]any{"action": "accept", "content": map[string]any{}}
		ask.always = map[string]any{"action": "accept", "content": map[string]any{}, "_meta": map[string]any{"persist": "session"}}
		tool, input = "mcp__"+q.Server+"__"+c.toolAsked(q), q.Meta.Params
	case "item/permissions/requestApproval":
		return nil, []any{codexReply(ask.id, map[string]any{"permissions": map[string]any{}, "scope": "turn"})}
	case "item/tool/requestUserInput":
		return nil, []any{codexReply(ask.id, map[string]any{"answers": map[string]any{}})}
	default:
		return nil, []any{map[string]any{"id": ask.id, "error": map[string]any{"code": -32601, "message": "RemoteArc does not answer this."}}}
	}
	if q.Reason != "" {
		input["description"] = q.Reason
	}
	c.asks[string(ask.id)] = ask
	request := map[string]any{"subtype": "can_use_tool", "tool_name": tool, "input": input}
	if q.ItemID != "" {
		request["tool_use_id"] = q.ItemID
	}
	return []string{jsonLine(claudeRequest(string(ask.id), request))}, nil
}

// toolAsked names the tool of a server; before 0.172.0 the question does not.
func (c *codex) toolAsked(q codexQuestion) string {
	for _, item := range c.items {
		if q.Meta.Tool == "" && str(item, "type") == "mcpToolCall" && str(item, "server") == q.Server && str(item, "status") == "inProgress" {
			return str(item, "tool")
		}
	}
	return q.Meta.Tool
}

func (c *codex) answer(args map[string]any) ([]any, error) {
	id, behavior := str(args, "request_id"), str(args, "behavior")
	ask, ok := c.asks[id]
	if !ok {
		return nil, errors.New("Codex no longer waits for this answer")
	}
	updates, _ := args["updated_permissions"].([]any)
	var answer any
	switch {
	case behavior == "allow" && len(updates) > 0:
		answer = ask.always
	case behavior == "allow":
		answer = ask.allow
	case behavior == "deny":
		answer = ask.declined
	default:
		return nil, errBehavior
	}
	delete(c.asks, id)
	back := []any{codexReply(ask.id, answer)}
	if why := str(args, "deny_message"); behavior == "deny" && why != "" && c.turn != "" {
		// An answer has no room for words of the person's own.
		sent := &sentMessage{id: newMessageID(), text: why, written: true, aside: true}
		c.a.messages = append(c.a.messages, sent)
		back = append(back, c.message(sent))
	}
	return back, nil
}

// withdrawn takes back a question that needs no answer any more, as when the
// turn was stopped.
func (c *codex) withdrawn(id string) []string {
	if _, ok := c.asks[id]; !ok {
		return nil
	}
	delete(c.asks, id)
	return []string{jsonLine(map[string]any{"type": "control_cancel_request", "request_id": id})}
}

func codexReply(id json.RawMessage, result any) map[string]any {
	return map[string]any{"id": id, "result": result}
}
