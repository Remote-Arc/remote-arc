package codingagent

import (
	"encoding/json"
	"regexp"
	"strings"
)

// How full Claude Code's context is, in its own numbers: the window it works in
// (which follows the person's own setting, not only the model's), where it
// compacts by itself, and what fills it. It is asked with get_context_usage
// after each turn and after it compacts. With "summary" it counts nothing anew
// and sends no request of its own (checked with 2.1.358). A Claude Code that
// does not know the request answers with an error, and nothing is passed on.
//
// Only numbers leave this computer: the totals, and each part's id, kind and
// size. The names of files, tools, skills and servers it also lists stay here.

const contextPrefix = "context-"

// contextPart is an id Claude Code gives a part of its context, such as
// "messages" or "mcp_tools". Anything else is passed on as "other".
var contextPart = regexp.MustCompile(`^[a-z_]{1,40}$`)

// contextKinds are the kinds of part that take room in the window.
var contextKinds = map[string]bool{"used": true, "buffer": true, "free": true}

func askContext() any {
	return claudeRequest(contextPrefix+newID(), map[string]any{"subtype": "get_context_usage", "detail": "summary"})
}

// endsTurnOrCompaction reports whether the line is the end of a turn or of a
// compaction, after which the context has changed.
func endsTurnOrCompaction(line string) bool {
	if !strings.Contains(line, `"result"`) && !strings.Contains(line, `"compact_boundary"`) {
		return false
	}
	var event struct {
		Type    string `json:"type"`
		Subtype string `json:"subtype"`
	}
	if json.Unmarshal([]byte(line), &event) != nil {
		return false
	}
	return event.Type == "result" || (event.Type == "system" && event.Subtype == "compact_boundary")
}

// contextAnswer reads an answer to askContext. own is true for one, and told is
// the line for the Relay, or "" when Claude Code had nothing to say.
func contextAnswer(line string) (own bool, told string) {
	if !strings.Contains(line, `"`+contextPrefix) || !strings.Contains(line, `"control_response"`) {
		return false, ""
	}
	var event struct {
		Type     string `json:"type"`
		Response struct {
			Subtype  string `json:"subtype"`
			ID       string `json:"request_id"`
			Response struct {
				Total     int  `json:"totalTokens"`
				Max       int  `json:"maxTokens"`
				Threshold int  `json:"autoCompactThreshold"`
				Auto      bool `json:"isAutoCompactEnabled"`
				Parts     []struct {
					ID     string `json:"id"`
					Kind   string `json:"kind"`
					Tokens int    `json:"tokens"`
				} `json:"categories"`
			} `json:"response"`
		} `json:"response"`
	}
	if json.Unmarshal([]byte(line), &event) != nil || event.Type != "control_response" ||
		!strings.HasPrefix(event.Response.ID, contextPrefix) {
		return false, ""
	}
	usage := event.Response.Response
	if event.Response.Subtype != "success" || usage.Total <= 0 || usage.Max <= 0 {
		return true, ""
	}
	parts := []map[string]any{}
	for _, part := range usage.Parts {
		if !contextKinds[part.Kind] || part.Tokens <= 0 {
			continue
		}
		id := part.ID
		if !contextPart.MatchString(id) {
			id = "other"
		}
		parts = append(parts, map[string]any{"id": id, "kind": part.Kind, "tokens": part.Tokens})
	}
	context := map[string]any{"type": "remote_arc", "subtype": "context", "used": usage.Total, "size": usage.Max,
		"auto_compact": usage.Auto, "parts": parts}
	if usage.Auto && usage.Threshold > 0 {
		context["compacts_at"] = usage.Threshold
	}
	return true, jsonLine(context)
}
