package codingagent

// What Codex does, told as `codex exec --json` prints it, which the Relay reads
// already (apps/relay/src/agents/agent-events.ts): the same facts under other
// names. What the Relay does not show, such as thinking, is left out.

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
	told := map[string]any{"id": id}
	status := str(item, "status")
	if name, ok := codexStatus[status]; ok {
		status = name
	}
	switch kind {
	case "agentMessage":
		if !over {
			return lines
		}
		told["type"], told["text"] = "agent_message", item["text"]
	case "commandExecution":
		// One that Codex leaves running ends long after its turn.
		if c.a.tasks == nil {
			c.a.tasks = map[string]bool{}
		}
		if c.a.tasks[id] = true; over {
			delete(c.a.tasks, id)
		}
		told["type"], told["status"] = "command_execution", status
		told["command"], told["aggregated_output"], told["exit_code"] = item["command"], str(item, "aggregatedOutput"), item["exitCode"]
	case "fileChange":
		told["type"], told["status"], told["changes"] = "file_change", status, codexChanges(item)
	case "mcpToolCall":
		told["type"], told["status"], told["server"], told["tool"] = "mcp_tool_call", status, item["server"], item["tool"]
	case "webSearch":
		told["type"], told["query"] = "web_search", item["query"]
	case "contextCompaction":
		if over {
			lines = append(lines, compactedLine)
		}
		return lines
	default:
		return lines
	}
	c.items[id] = item
	event := "item.started"
	if over {
		event = "item.completed"
	}
	return append(lines, jsonLine(map[string]any{"type": event, "item": told}))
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

// codexChanges are the files of an edit and what became of each, without what
// was written.
func codexChanges(item map[string]any) []map[string]any {
	out := []map[string]any{}
	changes, _ := item["changes"].([]any)
	for _, value := range changes {
		change, _ := value.(map[string]any)
		if path := str(change, "path"); path != "" {
			kind, _ := change["kind"].(map[string]any)
			out = append(out, map[string]any{"path": path, "kind": str(kind, "type")})
		}
	}
	return out
}

func codexPlan(p codexParams) string {
	steps := []any{}
	for _, step := range p.Plan {
		steps = append(steps, map[string]any{"text": step.Step, "completed": step.Status == "completed"})
	}
	return jsonLine(map[string]any{"type": "item.updated", "item": map[string]any{"id": "plan-" + p.TurnID, "type": "todo_list", "items": steps}})
}
