package codingagent

import (
	"encoding/json"
	"strings"
)

// partialsEnv asks Claude Code for its words as it writes them, as
// --include-partial-messages does (checked against 2.1.358). A version that does
// not know the variable, unlike the option, starts all the same and prints whole
// messages only.
const partialsEnv = "CLAUDE_CODE_INCLUDE_PARTIAL_MESSAGES"

type partialLine struct {
	Type   string  `json:"type"`
	Parent *string `json:"parent_tool_use_id"`
	Event  struct {
		Type  string `json:"type"`
		Block struct {
			Type     string `json:"type"`
			Text     string `json:"text"`
			Thinking string `json:"thinking"`
		} `json:"content_block"`
		Delta struct {
			Type     string `json:"type"`
			Text     string `json:"text"`
			Thinking string `json:"thinking"`
		} `json:"delta"`
	} `json:"event"`
	Message struct {
		Content []struct {
			Type string `json:"type"`
		} `json:"content"`
	} `json:"message"`
}

// thinks reports whether all that a line of its own has is a thought.
func (l partialLine) thinks() bool {
	for _, block := range l.Message.Content {
		if block.Type != "thinking" {
			return false
		}
	}
	return l.Type == "assistant" && len(l.Message.Content) > 0
}

// writes reads what Claude Code is writing. It reports whether the line is that,
// a part of a message, which is for this Agent alone: the message itself follows
// as soon as it is whole. What an agent it started writes is not said to the
// person.
func (c *claudeCode) writes(line string) (part bool) {
	d := &c.a.draft
	part = strings.Contains(line, `"stream_event"`)
	if !part && !(strings.Contains(line, `"assistant"`) && (d.open || strings.Contains(line, `"thinking"`))) {
		return false
	}
	var event partialLine
	if json.Unmarshal([]byte(line), &event) != nil {
		return false
	}
	own := event.Parent == nil
	if event.Type == "assistant" && own {
		for _, block := range event.Message.Content {
			d.printed = d.printed || (d.open && ((block.Type == "text" && !d.thought) || (block.Type == "thinking" && d.thought)))
		}
	}
	c.a.unhurried = event.thinks()
	if event.Type != "stream_event" || !own {
		return event.Type == "stream_event"
	}
	switch e := event.Event; e.Type {
	case "message_start":
		d.end(noLine) // the one before broke off
	case "content_block_start":
		switch e.Block.Type {
		case "text":
			d.begin(false)
			d.write(e.Block.Text)
		case "thinking":
			d.begin(true)
			d.write(e.Block.Thinking)
		}
	case "content_block_delta":
		switch e.Delta.Type {
		case "text_delta":
			d.write(e.Delta.Text)
		case "thinking_delta":
			d.write(e.Delta.Thinking)
		}
	}
	return true
}
