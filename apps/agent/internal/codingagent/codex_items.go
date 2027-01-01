package codingagent

import (
	"encoding/json"
	"strings"
	"time"
)

// What Codex does, told as `codex exec --json` prints it, which the Relay reads
// already (apps/relay/src/agents/agent-events.ts): the same facts under other
// names, and how long each took. What the Relay does not show is left out.

var codexStatus = map[string]string{"inProgress": "in_progress"}

// item is one step of the turn: a message, a command, an edit or a tool.
func (c *codex) item(item map[string]any, over bool) []string {
	id, kind := str(item, "id"), str(item, "type")
	if kind == "userMessage" {
		c.read(item)
		return c.a.told()
	}
	if !over {
		c.takeKept(turnCurrent) // Codex went on after them
	}
	lines := c.a.told()
	switch kind {
	case "agentMessage":
		if !over {
			c.a.draft.begin(false)
			return lines
		}
		c.a.draft.printed = true
		return append(lines, codexItem(true, map[string]any{"id": id, "type": "agent_message", "text": item["text"]}))
	case "reasoning":
		if !over {
			c.began(id)
			c.a.draft.begin(true)
		} else if told := c.thought(item); told != nil {
			c.a.unhurried, c.a.draft.printed = len(lines) == 0, c.a.draft.thought
			lines = append(lines, codexItem(true, told))
		} else if c.a.draft.thought {
			c.a.draft.end(noLine)
		}
		return lines
	case "contextCompaction":
		if over {
			lines = append(lines, compactedLine)
		}
		return lines
	case "exitedReviewMode": // what /review found
		if review := strings.TrimSpace(str(item, "review")); over && review != "" {
			c.a.draft.printed = true
			lines = append(lines, codexItem(true, map[string]any{"id": id, "type": "agent_message", "text": review}))
		}
		return lines
	case "enteredReviewMode":
		return lines
	case "subAgentActivity", "collabAgentToolCall":
		return append(lines, c.subagents(item, over, "")...)
	case "commandExecution":
		// One that Codex leaves running ends long after its turn.
		if c.a.tasks == nil {
			c.a.tasks = map[string]bool{}
		}
		if c.a.tasks[id] = true; over {
			delete(c.a.tasks, id)
		}
	}
	told := c.step(item, over)
	if told == nil {
		return lines
	}
	c.items[id] = item
	return append(lines, codexItem(over, told))
}

// codexItem is the line for an item, with the time as it begins.
func codexItem(over bool, told map[string]any) string {
	event := "item.completed"
	if !over {
		event, told["started_at_ms"] = "item.started", time.Now().UnixMilli()
	}
	return jsonLine(map[string]any{"type": event, "item": told})
}

// step is what Codex, or an agent it started, does on the computer; nil for
// anything else.
func (c *codex) step(item map[string]any, over bool) map[string]any {
	status := str(item, "status")
	if name, ok := codexStatus[status]; ok {
		status = name
	}
	told := map[string]any{"id": str(item, "id")}
	switch str(item, "type") {
	case "commandExecution":
		told["type"], told["status"] = "command_execution", status
		told["command"], told["aggregated_output"], told["exit_code"] = item["command"], str(item, "aggregatedOutput"), item["exitCode"]
	case "fileChange":
		told["type"], told["status"], told["changes"] = "file_change", status, codexChanges(item)
	case "mcpToolCall":
		told["type"], told["status"], told["server"], told["tool"] = "mcp_tool_call", status, item["server"], item["tool"]
		for name, value := range map[string]any{"arguments": short(item["arguments"]), "result": codexWords(item["result"]), "error": item["error"]} {
			if value != nil {
				told[name] = value
			}
		}
	case "webSearch":
		told["type"], told["query"] = "web_search", item["query"]
	default:
		return nil
	}
	if ms, _ := item["durationMs"].(float64); over && ms > 0 {
		told["duration_ms"] = int64(ms)
	}
	return told
}

// thought is the summary of what Codex thought, or how long it did. What it
// thought itself (`content`, which some models give) is never told. `codex exec`
// can print that as the item's `text`, so the Relay does not read it there.
func (c *codex) thought(item map[string]any) map[string]any {
	parts, _ := item["summary"].([]any)
	var said []string
	for _, part := range parts {
		if text, _ := part.(string); strings.TrimSpace(text) != "" {
			said = append(said, text)
		}
	}
	told := map[string]any{"id": str(item, "id"), "type": "reasoning", "summary": strings.Join(said, "\n\n")}
	c.took(str(item, "id"), told)
	if ms, _ := told["duration_ms"].(int64); ms < 1000 {
		delete(told, "duration_ms") // not worth telling
	}
	if len(said) == 0 && told["duration_ms"] == nil {
		return nil
	}
	return told
}

// began and took measure what Codex gives no time of.
func (c *codex) began(id string) {
	if c.since == nil {
		c.since = map[string]time.Time{}
	}
	c.since[id] = time.Now()
}

func (c *codex) took(id string, told map[string]any) {
	if ms := time.Since(c.since[id]).Milliseconds(); ms > 0 && !c.since[id].IsZero() {
		told["duration_ms"] = ms
	}
	delete(c.since, id)
}

// mostTold is how much of what a tool was given and gave back is told: the Relay
// keeps less.
const mostTold = 2000

// short is a tool's arguments, or their beginning as text.
func short(value any) any {
	text, err := json.Marshal(value)
	if err != nil || value == nil {
		return nil
	}
	if len(text) <= mostTold {
		return value
	}
	return strings.ToValidUTF8(string(text[:mostTold]), "")
}

// codexWords is the text a server's tool gave back. Pictures and the like stay here.
func codexWords(result any) any {
	from, _ := result.(map[string]any)
	content, _ := from["content"].([]any)
	words := []any{}
	for _, value := range content {
		part, _ := value.(map[string]any)
		if text := str(part, "text"); str(part, "type") == "text" && text != "" {
			if len(text) > mostTold {
				text = strings.ToValidUTF8(text[:mostTold], "")
			}
			words = append(words, map[string]any{"type": "text", "text": text})
		}
	}
	if len(words) == 0 {
		return nil
	}
	return map[string]any{"content": words}
}

// read notes that a message is in the conversation. Codex repeats each one
// there, newer versions with its id, others only in the order they went in. The
// one that begins a turn is read; one that joined it counts as read once Codex
// does something after it.
func (c *codex) read(item map[string]any) {
	if str(item, "id") == c.repeated {
		return // it says so twice: started and completed
	}
	c.repeated = str(item, "id")
	id := str(item, "clientId")
	c.names = c.names || id != ""
	for _, sent := range c.a.messages {
		if !sent.written || sent.taken || sent.kept || (c.names && sent.id != id) {
			continue
		}
		if sent == c.first {
			c.a.take(sent, turnNext)
		} else if sent.aside && sent.followed {
			c.a.take(sent, turnCurrent) // whatever comes next, Codex knows it
		} else {
			sent.kept = true
		}
		return
	}
}

// takeKept marks those in the conversation as read.
func (c *codex) takeKept(turn string) {
	for _, sent := range c.a.messages {
		if sent.kept {
			c.a.take(sent, turn)
		}
	}
}

// codexChanges are the files of an edit, what became of each and how many lines
// went and came, without what was written.
func codexChanges(item map[string]any) []map[string]any {
	out := []map[string]any{}
	changes, _ := item["changes"].([]any)
	for _, value := range changes {
		change, _ := value.(map[string]any)
		if path := str(change, "path"); path != "" {
			kind, _ := change["kind"].(map[string]any)
			told := map[string]any{"path": path, "kind": str(kind, "type")}
			told["added"], told["removed"] = changedLines(str(kind, "type"), str(change, "diff"))
			out = append(out, told)
		}
	}
	return out
}

// changedLines counts them: a new or deleted file comes as it is, another as a diff.
func changedLines(kind, diff string) (added, removed int) {
	lines := strings.Split(strings.TrimSuffix(diff, "\n"), "\n")
	if diff == "" {
		return 0, 0
	}
	switch kind {
	case "add":
		return len(lines), 0
	case "delete":
		return 0, len(lines)
	}
	for _, line := range lines {
		if strings.HasPrefix(line, "+") {
			added++
		} else if strings.HasPrefix(line, "-") {
			removed++
		}
	}
	return added, removed
}

func codexPlan(p codexParams) string {
	steps := []any{}
	for _, step := range p.Plan {
		status := step.Status
		if known := codexStatus[status]; known != "" {
			status = known
		}
		steps = append(steps, map[string]any{"text": step.Step, "completed": status == "completed", "status": status})
	}
	return jsonLine(map[string]any{"type": "item.updated", "item": map[string]any{"id": "plan-" + p.TurnID, "type": "todo_list", "items": steps}})
}
