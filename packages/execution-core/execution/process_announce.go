package execution

import (
	"errors"
	"regexp"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// Announce is what the Relay calls a background command whose end it wants to
// hear of at once: a coding agent's run and which of its turns the command is, or
// a command an agent waits for. The command is listed with it, so a Relay that
// lost the answer to its start finds the command again.
type Announce struct {
	Tag  string
	Turn int
}

// Ended is a command with an Announce that has ended. ExitCode is nil when a
// signal ended it.
type Ended struct {
	Announce
	ProcessID string
	ExitCode  *int
}

const maxAnnouncedTurn = 1_000_000

var announceTag = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// announceFrom reads start_process's announce, which an Agent that predates it
// ignores. It returns nil when the call has none.
func announceFrom(args map[string]any) (*Announce, error) {
	value, present := args["announce"]
	if !present {
		return nil, nil
	}
	asked, ok := value.(map[string]any)
	if !ok {
		return nil, errors.New("announce must be an object with a tag and a turn.")
	}
	tag := protocol.OptionalString(asked, "tag")
	turn, err := protocol.Integer(asked, "turn", 0, 1, maxAnnouncedTurn)
	if err != nil || turn == 0 || !announceTag.MatchString(tag) {
		return nil, errors.New("announce needs a tag of letters, digits, _ and - and a turn from 1.")
	}
	if !protocol.Bool(args, "background") {
		return nil, errors.New("announce is for a background command: a foreground one answers when it ends.")
	}
	return &Announce{Tag: tag, Turn: turn}, nil
}

// announceEnd tells OnEnd about a command that has ended, once whoever asks for
// its status is told so too.
func (p *Processes) announceEnd(m *managed) {
	if m.over != nil {
		m.over()
	}
	if m.announce == nil || p.OnEnd == nil {
		return
	}
	m.mu.Lock()
	code := m.code
	m.mu.Unlock()
	p.OnEnd(Ended{Announce: *m.announce, ProcessID: m.id, ExitCode: code})
}
