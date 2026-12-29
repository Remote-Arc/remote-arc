package codingagent

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
)

// An agent that shortens its conversation to fit forgets what it was told at the
// start. It says so here the moment it is done, and the Relay answers with that
// again (`after_compaction` in agent_session_input): the agent has it before it
// goes on, in the turn it is at. It never begins a turn of its own, which would
// be one more reply to the person about nothing. Where it comes too late, the
// Relay hears AGENT_TURN_OVER and tells the agent with its next turn.
//
// Codex takes it as a message that joins its turn, and so do those of the programs that
// speak ACP that have a way for one (acp.go). Claude Code asks for it: its
// SessionStart hook, matched on "compact", waits for this Agent's answer
// (checked with 2.1.83 to 2.1.358).

// compactedLine is what the Relay is told.
var compactedLine = jsonLine(map[string]any{"type": "remote_arc", "subtype": "compacted"})

const (
	// Claude Code puts a file's name in the place of a hook's text over 10,000
	// characters, so it is asked for in several parts.
	hookParts   = 4
	hookPartMax = 9000
	// hookSeconds is how long Claude Code waits before it goes on without.
	hookSeconds = 15
	hookPrefix  = "compacted-"
)

// claudeHooks are the hooks of agent_session_start's `answers_compacted`.
func claudeHooks() map[string]any {
	ids := []string{}
	for part := range hookParts {
		ids = append(ids, hookPrefix+strconv.Itoa(part))
	}
	return map[string]any{"SessionStart": []any{map[string]any{"matcher": "compact", "hookCallbackIds": ids, "timeout": hookSeconds}}}
}

// hooked reads Claude Code's request for it, or that it no longer waits. Neither
// is for the Relay: it is told in its own words, once every part is asked for.
func (c *claudeCode) hooked(line string) (own bool, lines []string, back []any) {
	if !strings.Contains(line, `"hook_callback"`) && !(c.waiting() && (strings.Contains(line, `"control_cancel_request"`) || strings.Contains(line, `"result"`))) {
		return false, nil, nil
	}
	var event struct {
		Type    string `json:"type"`
		ID      string `json:"request_id"`
		Request struct {
			Subtype  string `json:"subtype"`
			Callback string `json:"callback_id"`
			Input    struct {
				Agent string `json:"agent_id"`
			} `json:"input"`
		} `json:"request"`
	}
	if json.Unmarshal([]byte(line), &event) != nil {
		return false, nil, nil
	}
	switch {
	case event.Type == "result":
		c.hooks = [hookParts]string{} // it was stopped meanwhile
		return false, nil, nil
	case event.Type == "control_cancel_request" && slices.Contains(c.hooks[:], event.ID):
		c.hooks = [hookParts]string{}
		return true, nil, nil
	case event.Type != "control_request" || event.Request.Subtype != "hook_callback":
		return false, nil, nil
	}
	name, _ := strings.CutPrefix(event.Request.Callback, hookPrefix)
	part, err := strconv.Atoi(name)
	if err != nil || part < 0 || part >= hookParts || event.Request.Input.Agent != "" {
		// An agent that Claude Code started for itself was told nothing by the Relay.
		return true, nil, []any{hookAnswer(event.ID, "")}
	}
	if c.hooks[part] != "" {
		c.hooks = [hookParts]string{}
	}
	if c.hooks[part] = event.ID; c.waiting() {
		lines = append(lines, compactedLine)
	}
	return true, lines, nil
}

// waiting reports whether Claude Code waits for what it is to know again.
func (c *claudeCode) waiting() bool { return !slices.Contains(c.hooks[:], "") }

func (c *claudeCode) join(sent *sentMessage) []any {
	parts := hookTexts(sent.text)
	if !c.waiting() || parts == nil {
		return nil
	}
	back := []any{}
	for i, id := range c.hooks {
		back = append(back, hookAnswer(id, parts[i]))
	}
	c.hooks = [hookParts]string{}
	c.a.take(sent, turnCurrent)
	return back
}

func hookAnswer(id, text string) map[string]any {
	answer := map[string]any{}
	if text != "" {
		answer["hookSpecificOutput"] = map[string]any{"hookEventName": "SessionStart", "additionalContext": text}
	}
	return map[string]any{"type": "control_response", "response": map[string]any{"subtype": "success", "request_id": id, "response": answer}}
}

// hookTexts cuts the text into hookParts parts, at the end of a line where one is
// near, or returns nil when it is too long for them.
func hookTexts(text string) []string {
	parts := []string{}
	for range hookParts {
		end, size, newline := len(text), 0, 0
		for i, r := range text {
			if size += utf16.RuneLen(r); size > hookPartMax {
				end = i
				break
			}
			if r == '\n' && size > hookPartMax/2 {
				newline = i + 1
			}
		}
		if end < len(text) && newline > 0 {
			end = newline
		}
		parts = append(parts, text[:end])
		text = text[end:]
	}
	if text != "" {
		return nil
	}
	return parts
}

// join lets it into the turn at work, or not at all.
func (c *codex) join(sent *sentMessage) []any {
	if c.turn == "" || !c.takes(sent) {
		return nil
	}
	return []any{c.message(sent)}
}
