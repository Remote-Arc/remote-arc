package codingagent

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
)

var uuid = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// A message can come at any time, also while the agent works. When it goes in
// and when it is read is up to the agent (speaker.go); one that cannot go in yet
// waits here.

// MessagesCapability tells the Relay this Agent takes `message_id` in
// agent_session_start and agent_session_input, at any time, passes a message
// on once however often it comes, and says in the session's lines what became
// of it.
const MessagesCapability = "agent_session_messages_v1"

// errTurnOver answers a message for a turn that is over, or was. The Relay may
// have given it to the next one by then, which would read it twice.
var errTurnOver = errors.New("AGENT_TURN_OVER: the session is not at that turn, or has replied to it")

// What the Relay hears of a message.
const (
	messageWaiting = "waiting" // on this computer, not read yet
	messageTaken   = "taken"   // the agent reads it, in this turn or as the next one
	messageUntaken = "untaken" // the session ended before it was read
)

// How a message was read: a turn began with it, or it became part of the one at
// work. Two messages can begin the same turn.
const (
	turnNext    = "next"
	turnCurrent = "current"
)

// incoming is a message as the Relay sends it. turn is the Relay's own count of
// the conversation's turns: a higher one than the session is at begins the next,
// and the same is for the turn under way. 0 from a Relay that does not say.
type incoming struct {
	id, text string
	turn     int
	echo     bool   // its receipt says the words again
	aside    bool   // what it forgot as it shortened the conversation (compacted.go)
	later    bool   // it waits for the end of the turn, also where it could join it (acp_talk.go)
	command  string // the Relay says it is the AI's own command (codex_commands.go)
}

func incomingMessage(args map[string]any, words string) (in incoming, err error) {
	in = incoming{id: str(args, "message_id"), text: str(args, words), echo: args["echo"] == true, aside: args["after_compaction"] == true, later: args["after_turn"] == true, command: str(args, "command")}
	if in.id != "" && !uuid.MatchString(in.id) {
		return in, errors.New("message_id must be a UUID in lower case")
	}
	if turn, ok := args["turn"].(float64); ok {
		if in.turn = int(turn); float64(in.turn) != turn || turn < 1 || in.id == "" {
			return in, errors.New("turn must be a count from 1, and needs a message_id")
		}
	}
	if in.command != "" && !codexCommands[in.command] {
		return in, errors.New("command must be compact or review")
	}
	if in.aside && in.turn == 0 {
		return in, errors.New("after_compaction needs the turn it is for")
	}
	return in, nil
}

type sentMessage struct {
	id       string // a UUID: the Relay's, or this Agent's own
	followed bool   // the Relay gave the id and hears what becomes of it
	echo     bool
	text     string
	written  bool // the agent has it
	taken    bool // and reads it
	aside    bool // belongs to the turn at work: never begins one
	kept     bool // is in the conversation, but perhaps not looked at yet
	later    bool // begins a turn, and joins none
	command  string
}

// receipt is a line of this Agent's own among those the session prints: its
// place there tells which output came after the message was read.
type receipt struct {
	Type      string `json:"type"`
	Subtype   string `json:"subtype"`
	MessageID string `json:"message_id"`
	State     string `json:"state"`
	Turn      string `json:"turn,omitempty"`
	Text      string `json:"text,omitempty"`
}

func (sent *sentMessage) receipt(state, turn string) string {
	r := receipt{Type: "remote_arc", Subtype: "message", MessageID: sent.id, State: state, Turn: turn}
	if sent.echo {
		r.Text = sent.text
	}
	line, _ := json.Marshal(r)
	return string(line)
}

func newMessageID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func (m *Manager) write(s *session, values ...any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return m.writeLocked(s, values...)
}

func (m *Manager) writeLocked(s *session, values ...any) error {
	for _, value := range values {
		line, err := json.Marshal(value)
		if err != nil {
			return err
		}
		if s.exited || s.ending {
			return errSessionEnded
		}
		s.lastActive = m.Now()
		if _, err = s.stdin.Write(append(line, '\n')); err != nil {
			return err
		}
	}
	return nil
}

// tell writes what the speaker makes of a call.
func (m *Manager) tell(s *session, make func() ([]any, error)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	values, err := make()
	if err != nil {
		return err
	}
	return m.writeLocked(s, values...)
}

// say passes a message on to the agent and returns whether it waits or was
// read. One that came before is not passed on again.
func (m *Manager) say(s *session, in incoming) (state string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := &s.activity
	sent := a.message(in.id)
	if sent != nil && sent.taken {
		return messageTaken, nil
	}
	if s.exited || s.ending {
		return "", errSessionEnded
	}
	if sent != nil {
		return messageWaiting, nil
	}
	if in.aside && in.turn != a.turn {
		return "", errTurnOver
	}
	if in.turn > a.turn {
		a.turn, a.over = in.turn, false
	} else if in.turn > 0 && (in.turn < a.turn || a.over) {
		return "", errTurnOver
	}
	sent = &sentMessage{id: in.id, followed: in.id != "", text: in.text, echo: in.echo, later: in.later, command: in.command}
	if !sent.followed {
		sent.id = newMessageID()
	}
	if in.aside {
		values := s.speaker.join(sent)
		if values == nil {
			return "", errTurnOver
		}
		sent.written, sent.aside = true, true
		if state = messageWaiting; sent.taken {
			state = messageTaken
		}
		a.messages = append(a.messages, sent)
		return state, m.writeLocked(s, values...)
	}
	a.messages = append(a.messages, sent)
	s.lastActive = m.Now()
	return messageWaiting, m.passLocked(s)
}

// passLocked lets in what waits here, in order, as far as the agent takes it.
func (m *Manager) passLocked(s *session) error {
	for _, sent := range s.activity.messages {
		if sent.written {
			continue
		}
		if !s.speaker.takes(sent) {
			return nil
		}
		sent.written = true
		// A failure means it is ending: untakenLocked names what it did not read.
		if err := m.writeLocked(s, s.speaker.message(sent)); err != nil {
			return err
		}
	}
	return nil
}

// message finds one the Relay sent before.
func (a *activity) message(id string) *sentMessage {
	for _, sent := range a.messages {
		if sent.id == id {
			return sent
		}
	}
	return nil
}

// waits reports whether a message was not read yet.
func (a *activity) waits() bool {
	return slices.ContainsFunc(a.messages, func(sent *sentMessage) bool { return !sent.taken })
}

// unread are those the Relay follows that were not read yet. While there are any
// the turn goes on, also past a result.
func (a *activity) unread() (ids []string) {
	for _, sent := range a.messages {
		if sent.followed && !sent.taken {
			ids = append(ids, sent.id)
		}
	}
	return ids
}

// replied notes that a turn of the agent gave its result.
func (a *activity) replied() {
	a.draft.end(noLine) // it was stopped in the middle of a sentence
	a.over = a.turn > 0 && len(a.unread()) == 0
}

// reading reports whether the agent has one the Relay follows and did not say
// that it reads it.
func (a *activity) reading() bool {
	return slices.ContainsFunc(a.messages, func(sent *sentMessage) bool { return sent.followed && sent.written && !sent.taken })
}

// takeWritten marks what went in as read, for a Claude Code that does not say
// so itself; with followed, those the Relay follows, which go in one at a time.
func (a *activity) takeWritten(followed bool) {
	for _, sent := range a.messages {
		if sent.written && (sent.followed || !followed) {
			a.take(sent, a.turnNow())
		}
	}
}

// turnNow is how a message is read that is read now.
func (a *activity) turnNow() string {
	if a.inTurn {
		return turnCurrent
	}
	return turnNext
}

// take marks a message as read and keeps a line about it for the Relay.
func (a *activity) take(sent *sentMessage, turn string) {
	if sent == nil || sent.taken {
		return
	}
	if sent.taken = true; sent.followed {
		a.receipts = append(a.receipts, sent.receipt(messageTaken, turn))
	}
	sent.text = ""
}

// told returns the lines for the Relay since the last call.
func (a *activity) told() []string {
	lines := a.receipts
	a.receipts = nil
	return lines
}

// untakenLocked tells the Relay which messages the session ended without
// reading. The agent does not read them when its conversation goes on in another
// session, so the Relay sends them again there.
func (s *session) untakenLocked() (lines []string) {
	for _, sent := range s.activity.messages {
		if sent.followed && !sent.taken {
			lines = append(lines, sent.receipt(messageUntaken, ""))
		}
	}
	return lines
}
