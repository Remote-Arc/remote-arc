package codingagent

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"strings"
)

// The conversation with a program that speaks the Agent Client Protocol
// (acp.go). What this Agent asks of it has an id that says what it was, such as
// "ra:open" or "ra:say:3", so that the Relay knows from the lines alone whose
// answer it reads.
//
// In version 1 the answer to a prompt is the end of its turn, and there is one
// prompt at a time. In version 2 (a draft as of December 2026) that answer says only
// that the prompt is in the conversation; the turn is over once the program says that
// it is idle.

const (
	acpInitialize = "ra:initialize"
	acpOpen       = "ra:open"
	acpSay        = "ra:say:"
	acpJoin       = "ra:join:"
	acpAsked      = "ra:call:"
)

const (
	acpNoMethod  = -32601
	acpCancelled = -32800
)

var acpCallID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

type acp struct {
	a       *activity
	words   acpWords
	cwd     string
	servers []any
	opened  chan error
	lines   acpLines

	now     acpStep // what it was asked and has not answered yet
	todo    []acpStep
	ready   bool
	agreed  map[string]any // its answer to `initialize`
	version float64
	auth    json.RawMessage // the ways to sign in it names there
	answers map[string]json.RawMessage

	thread string // the conversation, by its own id
	says   int
	first  *sentMessage            // began the turn at work
	sent   map[string]*sentMessage // by request, until it answers
	ran    bool                    // it said that this turn runs
	asks   map[string]acpQuestion
}

// acpQuestion waits for the person: its id as the program wrote it, and what it is
// told when nobody answers any more.
type acpQuestion struct {
	id        json.RawMessage
	cancelled any
}

type acpLine struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
	Result json.RawMessage `json:"result"`
	Error  *acpError       `json:"error"`
}

type acpError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

func newACP(a *activity, words acpWords, cwd string, servers []any, opened chan error, look bool) *acp {
	c := &acp{a: a, words: words, cwd: cwd, servers: servers, opened: opened, sent: map[string]*sentMessage{}, asks: map[string]acpQuestion{}}
	c.lines = newACPLines(&c.words, &a.draft)
	c.now = acpStep{"initialize", acpInitialize, acpCall{Method: "initialize", Params: words.Initialize}}
	if look {
		c.answers = map[string]json.RawMessage{}
	}
	return c
}

func acpRequest(id, method string, params map[string]any) map[string]any {
	return map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params}
}

func acpReply(id json.RawMessage, result any) map[string]any {
	return map[string]any{"jsonrpc": "2.0", "id": id, "result": result}
}

func acpRefusal(id json.RawMessage, code int, message string) map[string]any {
	return map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": code, "message": message}}
}

// about is params for this conversation.
func (c *acp) about(params map[string]any) map[string]any {
	out := maps.Clone(params)
	if out == nil {
		out = map[string]any{}
	}
	out["sessionId"] = c.thread
	return out
}

func (c *acp) opening() []any {
	return []any{acpRequest(c.now.id, c.now.call.Method, c.now.call.Params)}
}

// tell lets start know that it is ready, or why it is not.
func (c *acp) tell(err error) {
	select {
	case c.opened <- err:
	default:
	}
}

func (c *acp) takes(sent *sentMessage) bool {
	if !c.ready {
		return false
	}
	if c.first == nil && !c.a.inTurn {
		return true
	}
	begun := c.first == nil || c.first.taken
	return begun && !sent.later && c.words.Join.Method != "" && c.offers(c.words.Join.Needs)
}

func (c *acp) message(sent *sentMessage) any {
	kind, call := acpSay, c.words.Say
	if c.first == nil && !c.a.inTurn {
		c.first, c.a.inTurn, c.a.idle = sent, true, false
	} else {
		kind, call = acpJoin, c.words.Join
	}
	c.says++
	id := fmt.Sprintf("%s%d", kind, c.says)
	c.sent[id] = sent
	params := c.about(call.Params)
	params["prompt"] = []any{map[string]any{"type": "text", "text": sent.text}}
	return acpRequest(id, call.Method, params)
}

// join is for what the program forgot as it shortened its conversation: a message for
// the turn at work alone, where the program takes one.
func (c *acp) join(sent *sentMessage) []any {
	if !c.a.inTurn || !c.takes(sent) {
		return nil
	}
	return []any{c.message(sent)}
}

// leave gives up on what was for the turn at work alone. The Relay did not hear that it
// was read, and tells the program again.
func (c *acp) leave(sent *sentMessage) {
	sent.written, sent.taken = sent.aside, sent.aside
}

func (c *acp) interrupt() []any {
	if !c.ready || !c.a.inTurn {
		return nil
	}
	back := []any{map[string]any{"jsonrpc": "2.0", "method": c.words.Cancel.Method, "params": c.about(c.words.Cancel.Params)}}
	for id, ask := range c.asks { // it waits for these before it stops
		back = append(back, acpReply(ask.id, ask.cancelled))
		delete(c.asks, id)
	}
	return back
}

// answer is the person's answer, which the Relay has put in the program's words, or
// anything else the Relay asks of it (`call`).
func (c *acp) answer(args map[string]any) ([]any, error) {
	if call, ok := args["call"].(map[string]any); ok {
		id, method := str(call, "id"), str(call, "method")
		params, _ := call["params"].(map[string]any)
		if !acpCallID.MatchString(id) || method == "" {
			return nil, errors.New("a call needs an id and a method")
		}
		return []any{acpRequest(acpAsked+id, method, c.about(params))}, nil
	}
	id := str(args, "request_id")
	ask, ok := c.asks[id]
	if !ok {
		return nil, errors.New("the agent no longer waits for this answer")
	}
	result, ok := args["result"].(map[string]any)
	if !ok {
		return nil, errors.New("an answer needs its result")
	}
	delete(c.asks, id)
	return []any{acpReply(ask.id, result)}, nil
}

func (c *acp) hear(line string) (lines []string, back []any) {
	var event acpLine
	if json.Unmarshal([]byte(line), &event) != nil {
		return nil, nil // a word of its own, which the protocol does not have
	}
	hasID := len(event.ID) > 0 && string(event.ID) != "null"
	switch {
	case event.Method == "" && hasID:
		return c.answered(line, event)
	case event.Method == "":
		return nil, nil
	case hasID:
		return c.asked(line, event)
	}
	return c.happened(line, event)
}

// answered is its reply to what it was asked.
func (c *acp) answered(line string, event acpLine) (lines []string, back []any) {
	var id string
	if json.Unmarshal(event.ID, &id) != nil {
		return nil, nil
	}
	if !c.ready && id == c.now.id {
		return c.stepped(line, event)
	}
	if strings.HasPrefix(id, acpAsked) {
		return c.lines.pass(nil, line), nil
	}
	sent := c.sent[id]
	if sent == nil {
		return nil, nil
	}
	delete(c.sent, id)
	switch joining := strings.HasPrefix(id, acpJoin); {
	case joining && event.Error == nil && has(event.Result, c.words.Join.Joined):
		c.a.take(sent, turnCurrent)
		return c.lines.pass(c.receipts(), line), nil
	case joining: // the turn is over by then, or takes no more: it begins the next
		c.leave(sent)
		c.a.turned = !c.a.inTurn
		return nil, nil
	case c.version >= 2 && event.Error == nil:
		c.began()
		return c.lines.pass(c.receipts(), line), nil
	}
	return c.over(line), nil
}

// has reports whether an answer has all of these in it.
func has(answer json.RawMessage, all map[string]any) bool {
	var said map[string]any
	_ = json.Unmarshal(answer, &said)
	for name, value := range all {
		if !reflect.DeepEqual(said[name], value) {
			return false
		}
	}
	return true
}

// asked passes on a question the Relay takes to the person. Any other is refused at
// once: the program would wait for an answer that never comes.
func (c *acp) asked(line string, event acpLine) ([]string, []any) {
	cancelled, ok := c.words.Asks[event.Method]
	if !ok {
		return nil, []any{acpRefusal(event.ID, acpNoMethod, "Method not found")}
	}
	c.asks[string(event.ID)] = acpQuestion{event.ID, cancelled}
	c.began()
	return c.lines.pass(c.receipts(), line), nil
}

// happened is what it says of its work.
func (c *acp) happened(line string, event acpLine) (lines []string, back []any) {
	switch {
	case event.Method == "session/update":
		return c.updated(line, event), nil
	case event.Method == "$/cancel_request":
		var cancel struct {
			RequestID json.RawMessage `json:"requestId"`
		}
		_ = json.Unmarshal(event.Params, &cancel)
		ask, waits := c.asks[string(cancel.RequestID)]
		if !waits {
			return nil, nil
		}
		delete(c.asks, string(cancel.RequestID))
		back = append(back, acpRefusal(ask.id, acpCancelled, "Request cancelled"))
	case c.lines.dropped(event.Method):
		return nil, nil
	}
	return c.lines.pass(nil, line), back
}

func (c *acp) updated(line string, event acpLine) []string {
	update, ok := readACPUpdate(event.Params)
	if !ok || c.lines.silent {
		return nil
	}
	if update.kind == "state_update" && update.session == c.thread {
		return c.stated(line, update)
	}
	if c.version < 2 && c.a.inTurn {
		c.began()
	}
	return c.lines.heard(c.receipts(), line, update)
}

// stated reads what version 2 says of the session as a whole.
func (c *acp) stated(line string, update acpUpdate) []string {
	var state struct {
		State      string            `json:"state"`
		StopReason string            `json:"stopReason"`
		Background []json.RawMessage `json:"background"`
	}
	_ = json.Unmarshal(update.raw, &state)
	c.a.tasks = map[string]bool{}
	for _, one := range state.Background {
		c.a.tasks[string(one)] = true
	}
	switch state.State {
	case "running", "requires_action":
		c.ran, c.a.inTurn, c.a.idle = true, true, false
	case "idle":
		// It says so again when what it runs in the background changes.
		if c.a.inTurn && (c.ran || state.StopReason != "") {
			return c.over(line)
		}
	}
	return c.lines.pass(c.receipts(), line)
}

// began notes that the turn at work has read what it began with. Another message can
// join it from then on.
func (c *acp) began() {
	if c.first != nil && !c.first.taken {
		c.a.take(c.first, turnNext)
		c.a.turned = true
	}
}

// receipts are this Agent's own lines about the messages that were read just now. What
// was written before that goes out before them.
func (c *acp) receipts() []string {
	told := c.a.told()
	if len(told) == 0 {
		return nil
	}
	return append(c.lines.written(nil), told...)
}

// over is the end of a turn, with the line that says so: what waits may go in now.
func (c *acp) over(line string) []string {
	c.began()
	lines := c.lines.over(c.receipts(), line)
	c.first, c.ran = nil, false
	clear(c.asks)
	for id, sent := range c.sent {
		if sent.aside {
			c.leave(sent)
			delete(c.sent, id)
		}
	}
	c.a.inTurn, c.a.idle, c.a.turned = false, true, true
	c.a.replied()
	return lines
}
