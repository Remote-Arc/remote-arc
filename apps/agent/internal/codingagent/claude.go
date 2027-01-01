package codingagent

import (
	"encoding/json"
	"errors"
)

// Claude Code runs as the Agent SDK runs it: -p with --input-format and
// --output-format stream-json and --permission-prompt-tool=stdio, so a tool
// call its permission mode does not allow arrives as a control_request
// (subtype can_use_tool) that waits for a control_response on stdin (checked
// against 2.1.330; AskUserQuestion too, answered in updatedInput).

var (
	claudeModes = map[string]bool{"acceptEdits": true, "manual": true, "plan": true, "auto": true}
	// Its --effort levels (checked against 2.1.330).
	claudeEfforts = map[string]bool{"low": true, "medium": true, "high": true, "xhigh": true, "max": true}
)

// claudeStart is the command for a session, and what it may do without asking.
func (m *Manager) claudeStart(args map[string]any, id string) (*agentStart, error) {
	ref, mode, model, effort := str(args, "session_ref"), str(args, "mode"), str(args, "model"), str(args, "effort")
	if !uuid.MatchString(ref) || !claudeModes[mode] {
		return nil, errors.New("agent_session_start needs a session id that is a UUID and a known mode")
	}
	if effort != "" && !claudeEfforts[effort] {
		return nil, errors.New("agent_session_start needs a known effort level")
	}
	configDir, err := accountDir("claude", str(args, "account"))
	if err != nil {
		return nil, err
	}
	// The Relay's own servers for this run, when it offers any.
	servers, err := serversFor(args, id)
	if err != nil {
		return nil, err
	}
	// What the person always allows, and the computer's protected paths that
	// Claude Code refuses in every mode (Relay's agent-protected-paths.ts).
	allow, deny := rules(args, "allow"), rules(args, "deny")
	permissions := map[string]any{"allow": append(allow, servers.allow...)}
	if len(deny) > 0 {
		permissions["deny"] = deny
	}
	own := map[string]any{"permissions": permissions}
	if args[thinkingArg] == true {
		own["showThinkingSummaries"] = true
	}
	if args[taskListArg] == true {
		own["env"] = claudeTaskList()
	}
	settings, _ := json.Marshal(own)
	argv := []string{"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose",
		"--permission-prompt-tool=stdio", "--permission-mode", mode, "--settings", string(settings)}
	if model != "" {
		argv = append(argv, "--model", model)
	}
	if effort != "" {
		argv = append(argv, "--effort", effort)
	}
	if args["resume"] == true {
		argv = append(argv, "--resume", ref)
	} else {
		argv = append(argv, "--session-id", ref)
	}
	argv = append(argv, servers.flags()...)
	cmd := m.agentCommand("claude", argv...)
	cmd.Env = withEnv(cmd, sessionStateEnv, "1")
	cmd.Env = withEnv(cmd, partialsEnv, "1")
	if configDir != "" {
		cmd.Env = withEnv(cmd, "CLAUDE_CONFIG_DIR", configDir)
	}
	return &agentStart{name: "Claude Code", cmd: cmd, servers: servers, speaker: func(a *activity) speaker {
		return &claudeCode{a: a, id: id, tells: args["answers_compacted"] == true}
	}}, nil
}

type claudeCode struct {
	a     *activity
	id    string
	tells bool              // the Relay tells it again what it forgot (compacted.go)
	hooks [hookParts]string // the requests it waits on for that
}

// opening does as the Agent SDK does: initialize, asking for a suggested next
// message after each reply (prompt_suggestion, checked against 2.1.351).
func (c *claudeCode) opening() []any {
	request := map[string]any{"subtype": "initialize", "promptSuggestions": true}
	if c.tells {
		request["hooks"] = claudeHooks()
	}
	return []any{claudeRequest("init-"+c.id, request)}
}

func claudeRequest(id string, request map[string]any) map[string]any {
	return map[string]any{"type": "control_request", "request_id": id, "request": request}
}

func (c *claudeCode) hear(line string) ([]string, []any) {
	// Its answer about its context is for the Relay in its own words, and no part of a turn.
	if own, told := contextAnswer(line); own {
		if told == "" {
			return c.a.told(), nil
		}
		return append(c.a.told(), told), nil
	}
	if c.writes(line) || countsThinking(line) {
		return nil, nil
	}
	own, lines, back := c.hooked(line)
	own = own || c.a.saw(line)
	lines = append(c.a.told(), lines...)
	if !own {
		lines = append(lines, withoutCopies(line))
	}
	if endsTurnOrCompaction(line) {
		back = append(back, askContext())
	}
	return lines, back
}

// takes lets a message in at any time, to be read as soon as the step Claude
// Code is on is over, in the same turn and without stopping anything (checked
// against 2.1.358; during a command, an agent it waits for and a question to
// the person). One that comes as the turn ends begins the next turn. Claude
// Code says when it begins to read one (`command_lifecycle`, "started").
//
// Before 2.1.207 it says nothing of the kind, and before 2.1 it reads the
// message only after the turn. There one the Relay follows waits until the turn
// is over, and goes in alone.
func (c *claudeCode) takes(sent *sentMessage) bool {
	if c.a.confirms || !sent.followed || c.a.messages[0] == sent {
		return true
	}
	return c.a.idle && !c.a.reading()
}

func (c *claudeCode) message(sent *sentMessage) any {
	return map[string]any{"type": "user", "uuid": sent.id, "priority": "next",
		"message": map[string]any{"role": "user", "content": sent.text}, "parent_tool_use_id": nil, "session_id": ""}
}

func (c *claudeCode) answer(args map[string]any) ([]any, error) {
	behavior := str(args, "behavior")
	answer := map[string]any{"behavior": behavior}
	switch behavior {
	case "allow":
		// Without an updated input Claude Code runs the tool with the one it asked about.
		if input, ok := args["updated_input"].(map[string]any); ok {
			answer["updatedInput"] = input
		}
		// Permission updates, such as a rule for the rest of the session or leaving plan mode.
		if updates, ok := args["updated_permissions"].([]any); ok && len(updates) > 0 {
			if len(updates) > 20 {
				return nil, errors.New("at most 20 permission updates")
			}
			for _, update := range updates {
				if _, ok := update.(map[string]any); !ok {
					return nil, errors.New("each permission update must be an object")
				}
			}
			answer["updatedPermissions"] = updates
		}
	case "deny":
		message := str(args, "deny_message")
		if message == "" {
			message = "The person declined this."
		}
		answer["message"] = message
	default:
		return nil, errBehavior
	}
	return []any{map[string]any{"type": "control_response", "response": map[string]any{"subtype": "success", "request_id": str(args, "request_id"), "response": answer}}}, nil
}

func (c *claudeCode) interrupt() []any {
	return []any{claudeRequest("interrupt-"+newID(), map[string]any{"subtype": "interrupt"})}
}
