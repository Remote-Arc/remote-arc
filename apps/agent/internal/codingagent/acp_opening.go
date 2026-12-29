package codingagent

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"strconv"
	"strings"
)

// What a program that speaks the Agent Client Protocol is asked before it gets a message
// (acp.go): `initialize`, what comes before a conversation, the way to open one, and what
// is set in it.

// acpStep is one of the calls before the program is ready for a message.
type acpStep struct {
	name string // of acpFailure.Step
	id   string
	call acpCall
}

// plan is what it is told once it answered `initialize`, as far as that answer allows.
func (c *acp) plan() error {
	add := func(name string, calls []acpCall) {
		for i, call := range calls {
			if c.offers(call.Needs) {
				c.todo = append(c.todo, acpStep{name, fmt.Sprintf("ra:%s:%d", name, i), call})
			}
		}
	}
	add("before", c.words.Before)
	opens := len(c.todo)
	for _, call := range c.words.Open {
		if c.offers(call.Needs) {
			c.todo = append(c.todo, acpStep{"open", acpOpen, call})
			break
		}
	}
	if len(c.todo) == opens {
		return errors.New("it has none of the ways to open this conversation")
	}
	add("after", c.words.After)
	return nil
}

// offers reports whether its answer to `initialize` has something at this path.
func (c *acp) offers(path string) bool {
	value := c.agreedAt(path)
	return path == "" || (value != nil && value != false)
}

func (c *acp) agreedAt(path string) any {
	var value any = c.agreed
	for _, name := range strings.Split(path, ".") {
		in, _ := value.(map[string]any)
		value = in[name]
	}
	return value
}

// tooOld is why the program is not to be used, or nil.
func (c *acp) tooOld() *acpFailure {
	for path, least := range c.words.AtLeast {
		version, _ := c.agreedAt(path).(string)
		if !versionAtLeast(version, least) {
			return &acpFailure{Step: "version", Message: "it is older than " + least + ", or does not say", Version: version}
		}
	}
	return nil
}

var versionNumbers = regexp.MustCompile(`\d+(?:\.\d+)*`)

func versionAtLeast(version, least string) bool {
	have, need := strings.Split(versionNumbers.FindString(version), "."), strings.Split(least, ".")
	for i := range need {
		number := 0
		if i < len(have) {
			var err error
			if number, err = strconv.Atoi(have[i]); err != nil {
				return false
			}
		}
		if wanted, _ := strconv.Atoi(need[i]); number != wanted {
			return number > wanted
		}
	}
	return true
}

// next asks the next of them, or lets the messages in.
func (c *acp) next() []any {
	if len(c.todo) == 0 {
		c.now, c.ready = acpStep{}, true
		c.a.idle, c.a.turned = true, true
		c.tell(nil)
		return nil
	}
	c.now, c.todo = c.todo[0], c.todo[1:]
	params := c.now.call.Params
	switch c.now.name {
	case "open":
		if params = maps.Clone(params); params == nil {
			params = map[string]any{}
		}
		params["cwd"], params["mcpServers"] = c.cwd, c.servers
		c.lines.silent = c.now.call.Replays
	case "after":
		params = c.about(params)
	}
	return []any{acpRequest(c.now.id, c.now.call.Method, params)}
}

// stepped goes on once a call before the first message was answered.
func (c *acp) stepped(line string, event acpLine) (lines []string, back []any) {
	step := c.now
	c.lines.silent = false
	if c.answers != nil && event.Error == nil {
		c.answers[step.id] = event.Result
	}
	if event.Error != nil {
		if step.call.Optional {
			return c.lines.pass(nil, line), c.next()
		}
		c.tell(&acpFailure{Step: step.name, Method: step.call.Method, Code: event.Error.Code, Message: event.Error.Message, Data: event.Error.Data})
		return nil, nil
	}
	switch step.name {
	case "initialize":
		_ = json.Unmarshal(event.Result, &c.agreed)
		c.version, _ = c.agreed["protocolVersion"].(float64)
		c.auth, _ = json.Marshal(c.agreed["authMethods"])
		if failure := c.tooOld(); failure != nil {
			c.tell(failure)
			return nil, nil
		}
		if err := c.plan(); err != nil {
			c.tell(&acpFailure{Step: "open", Message: err.Error()})
			return nil, nil
		}
	case "open":
		var opened struct {
			SessionID string `json:"sessionId"`
		}
		_ = json.Unmarshal(event.Result, &opened)
		if c.thread = opened.SessionID; c.thread == "" {
			c.thread = str(step.call.Params, "sessionId")
		}
		if c.thread == "" {
			c.tell(&acpFailure{Step: "open", Method: step.call.Method, Message: "it named no conversation"})
			return nil, nil
		}
		c.lines.thread = c.thread
	}
	return c.lines.pass(nil, line), c.next()
}
