package codingagent

import (
	"bytes"
	"encoding/json"
	"strings"
)

// What an AI lets see of its thinking is a summary, never the thinking itself, and
// only where the Relay asks for it as a session starts (thinkingArg):
//
//   - Claude Code takes a setting, `showThinkingSummaries`. It works from 2.1.339;
//     every version before starts as ever and shows none (checked from 2.0.28).
//     Its option --thinking-display stops older versions from starting at all, and
//     asking for it later makes 2.1.83 to 2.1.195 forget the person's own limit on
//     thinking, even that it is turned off.
//   - Codex takes `model_reasoning_summary` with the conversation (checked against
//     0.135.0 to 0.180.0).
//
// The line that has a thought waits here for the next one, so that it costs the
// Relay nothing of its own (hurriesLocked).
const thinkingArg = "thinking_summaries"

// countsThinking reports a line that says only how much Claude Code has thought up
// to now, which it prints about each second while it does.
func countsThinking(line string) bool {
	if len(line) > 4<<10 || !strings.Contains(line, `"thinking_tokens"`) {
		return false
	}
	var event sessionLine
	return json.Unmarshal([]byte(line), &event) == nil && event.Type == "system" && event.Subtype == "thinking_tokens"
}

// hurriesLocked reports whether what is kept goes to the Relay now. A thought waits
// for what comes after it. A page that follows a reply as it is written needs all
// that was before it.
func (s *session) hurriesLocked(heard int) bool {
	a := &s.activity
	if heard > 0 && !a.unhurried {
		return true
	}
	return a.draft.open && !a.draft.thought && a.draft.followed && s.next() > s.pushed
}

// copies are what Claude Code adds to a tool's result for itself: the whole file
// before an edit, and what the line has already.
var copies = []string{"originalFile", "oldString", "newString", "file", "stdout", "stderr"}

// withoutCopies is the line without them. What an edit changed stays.
func withoutCopies(line string) string {
	if !strings.Contains(line, `"tool_use_result"`) {
		return line
	}
	var event map[string]json.RawMessage
	var result map[string]json.RawMessage
	if json.Unmarshal([]byte(line), &event) != nil || json.Unmarshal(event["tool_use_result"], &result) != nil {
		return line // it can be plain text
	}
	before := len(result)
	for _, name := range copies {
		delete(result, name)
	}
	if len(result) == before {
		return line
	}
	event["tool_use_result"] = plainJSON(result)
	return string(plainJSON(event))
}

func plainJSON(value any) json.RawMessage {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(value)
	return bytes.TrimRight(out.Bytes(), "\n")
}
