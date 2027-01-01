package codingagent

import (
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Codex is spoken to through `codex app-server`: JSON-RPC, one message a line
// (checked against 0.80.0 to 0.180.0). It keeps the conversations of `codex
// exec`: the same ids, files and running total of tokens, so either goes on with
// what the other began. Its questions reach the person, which `codex exec`
// cannot do.
//
// A message during a turn joins it (`turn/steer`): Codex reads it as soon as
// the step it is on is over. Versions before 0.135.0 cannot do that, or go wrong
// now and then when one comes just as the turn ends: they keep it without a
// word, or never say that the turn is over. There it begins the next turn.
//
// The Relay is told what `codex exec --json` prints (codex_items.go), and asked
// as Claude Code asks (codex_asks.go).

// CodexCapability tells the Relay that agent_session_start takes `agent: codex`.
const CodexCapability = "agent_session_codex_v1"

var (
	codexModes   = map[string]bool{"workspace-write": true, "read-only": true}
	codexEfforts = map[string]bool{"low": true, "medium": true, "high": true, "xhigh": true, "max": true, "ultra": true}
)

// codexNoSteer is the user agent of those before 0.135.0, such as
// "remote_arc/0.99.0 (…)".
var codexNoSteer = regexp.MustCompile(`^[^/ ]+/0\.(\d\d?|1[0-2]\d|13[0-4])\.`)

// openWithin is how long Codex may take to open a conversation.
const openWithin = 45 * time.Second

// endsWithin is how long an agent that took no message may take to end.
const endsWithin = 5 * time.Second

// codexStart is the command for a session. All that belongs to this session is
// said over stdin: settings, folder and the token of a server.
func (m *Manager) codexStart(args map[string]any, cwd string) (*agentStart, error) {
	ref, mode, model, effort := str(args, "session_ref"), str(args, "mode"), str(args, "model"), str(args, "effort")
	resume := args["resume"] == true
	if !codexModes[mode] || (ref != "" && !uuid.MatchString(ref)) || (resume && ref == "") {
		return nil, errors.New("agent_session_start needs a known mode, and the conversation's id, a UUID, to go on with it")
	}
	if effort != "" && !codexEfforts[effort] {
		return nil, errors.New("agent_session_start needs a known effort level")
	}
	home, err := accountDir("codex", str(args, "account"))
	if err != nil {
		return nil, err
	}
	offered, err := offeredServers(args)
	if err != nil {
		return nil, err
	}
	config := map[string]any{}
	if effort != "" {
		config["model_reasoning_effort"] = effort
	}
	if args[thinkingArg] == true {
		config["model_reasoning_summary"] = "concise" // its models give none unasked
	}
	if args[taskListArg] == true {
		config[codexTaskList] = true
	}
	for _, server := range offered {
		if server.name == desktopServerName {
			// The Relay asks the owner about the desktop itself (agent-desktop.ts).
			server.allow = append(server.allow, desktopAct)
		}
		key := "mcp_servers." + server.name
		config[key+".url"] = server.address
		config[key+".http_headers"] = server.headers()
		for _, tool := range server.allow {
			config[key+".tools."+tool+".approval_mode"] = "approve"
		}
	}
	open := map[string]any{"cwd": cwd, "sandbox": mode, "approvalPolicy": "never", "config": config}
	if args["ask"] == true {
		open["approvalPolicy"] = "on-request"
	}
	if model != "" {
		open["model"] = model
	}
	method := "thread/start"
	if resume {
		method = "thread/resume"
		open["threadId"], open["excludeTurns"] = ref, true
	}
	cmd := m.agentCommand("codex", "app-server")
	if home != "" {
		cmd.Env = withEnv(cmd, "CODEX_HOME", home)
	}
	opened := make(chan error, 1)
	return &agentStart{name: "Codex", cmd: cmd, opened: opened, speaker: func(a *activity) speaker {
		return &codex{a: a, method: method, open: open, opened: opened, sent: map[int]*sentMessage{}, asks: map[string]codexAsk{}, items: map[string]map[string]any{}}
	}}, nil
}

type codex struct {
	a      *activity
	method string
	open   map[string]any
	opened chan error

	thread    string
	turn      string       // the turn at work
	first     *sentMessage // began the turn that is about to start or at work
	calls     int
	sent      map[int]*sentMessage // by request, until Codex answers it
	steers    bool                 // a message can join a turn
	refuse    string               // this turn takes no message
	command   string               // the turn is that command's of Codex's own (codex_commands.go)
	noCompact bool                 // Codex cannot compact when asked
	names     bool                 // it repeats a message with its id
	repeated  string               // the last one it repeated, by its own id
	usage     map[string]any
	asks      map[string]codexAsk
	items     map[string]map[string]any // what this turn does, by id
	since     map[string]time.Time      // when it began what Codex gives no time of
	subs      map[string]*codexSubagent // by their conversation (codex_subagents.go)
}

type codexLine struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
	Result struct {
		UserAgent string `json:"userAgent"`
		Thread    struct {
			ID string `json:"id"`
		} `json:"thread"`
	} `json:"result"`
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

type codexParams struct {
	ThreadID string `json:"threadId"`
	TurnID   string `json:"turnId"`
	Turn     struct {
		ID     string `json:"id"`
		Status string `json:"status"`
		Error  *struct {
			Message string `json:"message"`
		} `json:"error"`
	} `json:"turn"`
	Item         map[string]any `json:"item"`
	Delta        string         `json:"delta"`
	SummaryIndex int            `json:"summaryIndex"`
	TokenUsage   struct {
		Total struct {
			Input     int `json:"inputTokens"`
			Cached    int `json:"cachedInputTokens"`
			Output    int `json:"outputTokens"`
			Reasoning int `json:"reasoningOutputTokens"`
		} `json:"total"`
		Last struct {
			Total int `json:"totalTokens"`
		} `json:"last"`
		Window *int `json:"modelContextWindow"`
	} `json:"tokenUsage"`
	Plan []struct {
		Step   string `json:"step"`
		Status string `json:"status"`
	} `json:"plan"`
	RequestID json.RawMessage `json:"requestId"`
}

const (
	codexInitialize = 1
	codexOpen       = 2
)

func (c *codex) call(method string, params map[string]any) map[string]any {
	c.calls++
	return map[string]any{"id": c.calls, "method": method, "params": params}
}

func (c *codex) opening() []any {
	return []any{c.call("initialize", map[string]any{"clientInfo": map[string]any{"name": "remote_arc", "title": "RemoteArc", "version": "1"}})}
}

func (c *codex) takes(sent *sentMessage) bool {
	if c.thread == "" || (c.first != nil && c.turn == "") {
		return false // it opens, or a turn is about to begin
	}
	if c.turn != "" && (c.command != "" || sent.command != "") {
		return false // a command's turn takes no message, and a command waits for its own
	}
	return c.turn == "" || (c.steers && c.refuse != c.turn)
}

func (c *codex) message(sent *sentMessage) any {
	params := map[string]any{"threadId": c.thread, "clientUserMessageId": sent.id,
		"input": []any{map[string]any{"type": "text", "text": sent.text, "text_elements": []any{}}}}
	method := "turn/start"
	if sent.command != "" && c.turn == "" {
		method, params = codexCommand(c.thread, sent)
		c.command, c.first, c.a.idle = sent.command, sent, false
	} else if c.turn != "" {
		method, params["expectedTurnId"] = "turn/steer", c.turn
	} else {
		c.first, c.a.idle = sent, false
	}
	value := c.call(method, params)
	c.sent[c.calls] = sent
	return value
}

func (c *codex) interrupt() []any {
	if c.turn == "" {
		return nil
	}
	return []any{c.call("turn/interrupt", map[string]any{"threadId": c.thread, "turnId": c.turn})}
}

func (c *codex) hear(line string) (lines []string, back []any) {
	var event codexLine
	if json.Unmarshal([]byte(line), &event) != nil {
		return nil, nil
	}
	switch {
	case event.Method == "":
		return c.answered(event)
	case len(event.ID) > 0:
		return c.asked(event)
	}
	return c.happened(event)
}

// answered is Codex's reply to what it was sent.
func (c *codex) answered(event codexLine) (lines []string, back []any) {
	id, _ := strconv.Atoi(string(event.ID))
	switch {
	case id == codexInitialize || id == codexOpen:
		if event.Error != nil {
			c.ready(errors.New(event.Error.Message))
		} else if id == codexInitialize {
			c.steers = !codexNoSteer.MatchString(event.Result.UserAgent)
			c.noCompact = codexNoCompact.MatchString(event.Result.UserAgent)
			return nil, []any{map[string]any{"method": "initialized"}, c.call(c.method, c.open)}
		} else {
			c.thread, c.a.idle, c.a.turned = event.Result.Thread.ID, true, true
			c.ready(nil)
			return []string{jsonLine(map[string]any{"type": "thread.started", "thread_id": c.thread})}, nil
		}
	case event.Error != nil:
		sent := c.sent[id]
		if sent == nil || sent.taken {
			break
		}
		if sent == c.first { // no turn began
			c.a.take(sent, turnNext)
			why := event.Error.Message
			if c.command != "" && (c.command == "compact" && c.noCompact || unknownMethod(event.Error.Code, why)) {
				why = codexTooOld
			}
			lines = append(c.a.told(), codexFailed(why))
			c.over()
			c.a.replied()
			break
		}
		// The turn was over by then, or takes no message: it begins the next.
		c.again(sent)
		c.refuse, c.a.turned = c.turn, true
	}
	delete(c.sent, id)
	return lines, nil
}

// ready tells start that the conversation is open, or why it is not.
func (c *codex) ready(err error) {
	select {
	case c.opened <- err:
	default:
	}
}

// happened is what Codex says of its work.
func (c *codex) happened(event codexLine) (lines []string, back []any) {
	var p codexParams
	if json.Unmarshal(event.Params, &p) != nil {
		return nil, nil
	}
	if p.ThreadID != c.thread {
		return c.elsewhere(event.Method, p), nil
	}
	switch event.Method {
	case "turn/started":
		c.turn, c.a.inTurn, c.a.idle, c.a.turned = p.Turn.ID, true, false, true
		c.takeKept(turnNext) // completed began it for them
		if c.command != "" {
			c.a.take(c.first, turnNext) // Codex repeats no command
		}
		return c.a.told(), nil
	case "item/started", "item/completed":
		return c.item(p.Item, event.Method == "item/completed"), nil
	case "item/agentMessage/delta", "item/reasoning/summaryTextDelta": // of what began last
		c.a.draft.write(p.Delta)
	case "item/reasoning/summaryPartAdded":
		if p.SummaryIndex > 0 {
			c.a.draft.write("\n\n")
		}
	case "turn/plan/updated":
		return []string{codexPlan(p)}, nil
	case "thread/tokenUsage/updated":
		t := p.TokenUsage.Total
		c.usage = map[string]any{"input_tokens": t.Input, "cached_input_tokens": t.Cached, "output_tokens": t.Output, "reasoning_output_tokens": t.Reasoning}
		// How full the context is: what the last request held, out of the model's window.
		if w := p.TokenUsage.Window; w != nil && *w > 0 && p.TokenUsage.Last.Total > 0 {
			c.usage["context_tokens"], c.usage["context_window"] = p.TokenUsage.Last.Total, *w
		}
	case "serverRequest/resolved":
		return c.withdrawn(string(p.RequestID)), nil
	case "turn/completed":
		return c.completed(p)
	}
	return nil, nil
}

func (c *codex) completed(p codexParams) (lines []string, back []any) {
	// What began the turn never goes in again, unless the turn was stopped before
	// it was read: it could fail again without end. A command was taken as its
	// turn began, and is not run again: a review costs the plan.
	if p.Turn.Status != "interrupted" {
		c.a.take(c.first, turnNext)
	}
	if p.Turn.Status == "failed" {
		c.takeKept(turnCurrent)
	}
	for _, sent := range c.a.messages {
		if sent.aside && sent.followed && !sent.taken {
			c.again(sent) // it was for this turn alone, which has its reply now
		}
	}
	lines = c.a.told()
	for id := range c.asks {
		lines = append(lines, c.withdrawn(id)...)
	}
	switch {
	case p.Turn.Status == "completed":
		lines = append(lines, jsonLine(map[string]any{"type": "turn.completed", "usage": c.usage}))
	case p.Turn.Error != nil && p.Turn.Error.Message != "":
		lines = append(lines, codexFailed(p.Turn.Error.Message))
	default:
		lines = append(lines, codexFailed("The turn was stopped."))
	}
	c.over()
	c.a.replied()
	var kept *sentMessage
	for _, sent := range c.a.messages {
		if sent.kept && !sent.taken {
			kept = sent
		} else if sent.written && !sent.taken {
			c.again(sent) // a turn that is stopped forgets what it did not read
		}
	}
	if kept != nil {
		// Some versions (0.135.0 to 0.160.0) put a message that comes as the turn
		// ends in the conversation and stop there. A turn without words of its own
		// goes on from it.
		c.first, c.a.idle = kept, false
		back = append(back, c.call("turn/start", map[string]any{"threadId": c.thread, "input": []any{}}))
		c.sent[c.calls] = kept
	}
	return lines, back
}

// again lets a message that was not read wait for its next chance.
func (c *codex) again(sent *sentMessage) {
	sent.written, sent.taken = sent.aside, sent.aside
}

// over is the end of a turn: what waits may go in now.
func (c *codex) over() {
	c.turn, c.first, c.refuse, c.command = "", nil, "", ""
	c.sent, c.items = map[int]*sentMessage{}, map[string]map[string]any{}
	c.a.inTurn, c.a.idle, c.a.turned = false, true, true
}

func codexFailed(message string) string {
	return jsonLine(map[string]any{"type": "turn.failed", "error": map[string]any{"message": strings.TrimSpace(message)}})
}

func jsonLine(value any) string {
	line, _ := json.Marshal(value)
	return string(line)
}
