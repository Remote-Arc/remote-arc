package codingagent

import (
	"fmt"
	"io"
	"os/exec"
	"time"
)

// speaker is how one coding agent is spoken to over its stdin and stdout:
// Claude Code (claude.go), Codex (codex.go) and those that speak the Agent Client
// Protocol (acp.go). The Relay is told the same things in the same words by the
// first two, and reads the lines of the others itself. Everything but argv is called
// with the session locked.
type speaker interface {
	// opening is written before anything else.
	opening() []any
	// hear reads a line the agent printed. It returns those the Relay is sent
	// for it, and what is written back.
	hear(line string) (lines []string, back []any)
	// takes reports whether a message can go in now, or waits here.
	takes(*sentMessage) bool
	// message is how it goes in.
	message(*sentMessage) any
	// join is how one goes in that is for the turn at work alone (compacted.go),
	// or nil where it no longer can.
	join(*sentMessage) []any
	// answer is the person's answer to a question.
	answer(args map[string]any) ([]any, error)
	// interrupt stops the turn at work, when there is one.
	interrupt() []any
}

// agentStart is a coding agent about to be started for a session.
type agentStart struct {
	name    string
	cmd     *exec.Cmd
	speaker func(*activity) speaker
	servers *sessionServers
	// opened hears once whether it is ready to be spoken to; nil when the
	// process alone says enough.
	opened  chan error
	within  time.Duration     // how long that may take, where it is not openWithin
	failed  func(error) error // what is said of a process that did not start
	secrets []string          // what it is given and must not come back in its errors
}

// launch starts the command with its three streams open.
func (a *agentStart) launch() (stdin io.WriteCloser, stdout, stderr io.Reader, err error) {
	if stdin, err = a.cmd.StdinPipe(); err != nil {
		return nil, nil, nil, err
	}
	if stdout, err = a.cmd.StdoutPipe(); err != nil {
		return nil, nil, nil, err
	}
	if stderr, err = a.cmd.StderrPipe(); err != nil {
		return nil, nil, nil, err
	}
	if err = a.cmd.Start(); err != nil {
		if a.failed != nil {
			return nil, nil, nil, a.failed(err)
		}
		return nil, nil, nil, fmt.Errorf("%s did not start: %w (is it installed on this computer?)", a.name, err)
	}
	return stdin, stdout, stderr, nil
}
