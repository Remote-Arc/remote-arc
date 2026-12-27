package codingagent

import "path"

// An agent that Codex started for a part of its work. What it does comes over the same
// connection, under a conversation of its own, and is told as a step of ours: started,
// each of its steps with the step they belong to (`by`), and its last words as what came
// of it. They are not what Codex says to the person.
type codexSubagent struct {
	id   string // the step that started it
	name string
	by   string // the step of the sub-agent that started it, where that was one
	said string
}

// subagents reads both ways Codex tells of them: subAgentActivity since 0.17x, and the
// calls of a tool before that (collabAgentToolCall). `by` is whose conversation it is said in.
func (c *codex) subagents(item map[string]any, over bool, by string) []string {
	if str(item, "type") == "subAgentActivity" {
		thread := str(item, "agentThreadId")
		switch str(item, "kind") {
		case "started":
			if !over {
				return nil // it is told twice, at once
			}
			return c.subagentStarts(thread, codexSubagent{id: str(item, "id"), name: path.Base(str(item, "agentPath")), by: by})
		case "completed":
			if over {
				return c.subagentOver(thread, "completed", "")
			}
		case "interrupted":
			if over {
				return c.subagentOver(thread, "stopped", "")
			}
		}
		return nil
	}
	if !over {
		return nil
	}
	var lines []string
	if threads, _ := item["receiverThreadIds"].([]any); str(item, "tool") == "spawnAgent" && len(threads) == 1 {
		thread, _ := threads[0].(string)
		lines = c.subagentStarts(thread, codexSubagent{id: str(item, "id"), name: str(item, "prompt"), by: by})
	}
	states, _ := item["agentsStates"].(map[string]any)
	for thread, value := range states {
		state, _ := value.(map[string]any)
		if status := codexSubagentStates[str(state, "status")]; status != "" {
			lines = append(lines, c.subagentOver(thread, status, str(state, "message"))...)
		}
	}
	return lines
}

var codexSubagentStates = map[string]string{"completed": "completed", "errored": "failed", "interrupted": "stopped", "shutdown": "stopped"}

func (c *codex) subagentStarts(thread string, sub codexSubagent) []string {
	if thread == "" || sub.id == "" || c.subs[thread] != nil {
		return nil
	}
	if c.subs == nil {
		c.subs = map[string]*codexSubagent{}
	}
	c.subs[thread] = &sub
	c.began(sub.id)
	return []string{codexItem(false, subagentItem(&sub, "in_progress"))}
}

func (c *codex) subagentOver(thread, status, said string) []string {
	sub := c.subs[thread]
	if sub == nil || sub.id == "" {
		return nil
	}
	if said == "" {
		said = sub.said
	}
	told := subagentItem(sub, status)
	if said != "" {
		told["text"] = said
	}
	c.took(sub.id, told)
	sub.id = "" // it is over; what it is sent later is its own
	return []string{codexItem(true, told)}
}

func subagentItem(sub *codexSubagent, status string) map[string]any {
	told := map[string]any{"id": sub.id, "type": "sub_agent", "name": sub.name, "status": status}
	if sub.by != "" {
		told["by"] = sub.by
	}
	return told
}

// elsewhere is what happened in another conversation than ours.
func (c *codex) elsewhere(method string, p codexParams) []string {
	sub := c.subs[p.ThreadID]
	if sub == nil || sub.id == "" || (method != "item/started" && method != "item/completed") {
		return nil
	}
	over := method == "item/completed"
	switch str(p.Item, "type") {
	case "subAgentActivity", "collabAgentToolCall":
		return c.subagents(p.Item, over, sub.id)
	case "agentMessage":
		if over {
			sub.said = str(p.Item, "text")
		}
		return nil
	}
	told := c.step(p.Item, over)
	if told == nil {
		return nil
	}
	told["by"] = sub.id
	return []string{codexItem(over, told)}
}
