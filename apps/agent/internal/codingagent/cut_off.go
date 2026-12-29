package codingagent

import "time"

// The end of a coding agent in the middle of its work means one of two things. It
// failed, and the Relay is to hear so. Or this Agent is ending as well, for an
// update, a restart or because the computer shuts down: then the Relay is told
// nothing, finds the session gone once an Agent is back, and has the conversation
// go on (apps/relay/src/agents/manager/restarted.ts). A system ends all programs
// together, so the coding agent can be gone a little before this Agent hears of it.

// EndsWithin is how long after a coding agent this Agent may learn that it ends too.
const EndsWithin = time.Second

// CutOff waits that long, and reports whether this Agent, of which ending is
// closed as it ends, ends as well.
func CutOff(ending <-chan struct{}) bool {
	select {
	case <-ending:
		return true
	case <-time.After(EndsWithin):
		return false
	}
}

// endNow ends the session on purpose: whoever asked hears at once that it is over.
func (s *session) endNow() {
	s.mu.Lock()
	s.meant = true
	s.mu.Unlock()
	terminateTree(s.cmd)
}

// atWorkLocked reports whether the turn that the Relay waits for has no reply yet.
func (s *session) atWorkLocked() bool { return !s.meant && !s.ending && !s.activity.over }

// wait follows a session to its end.
func (m *Manager) wait(s *session) {
	// Wait closes the pipes once the process exits, so read them to the end
	// first: otherwise its last lines, often the reply's result, can be lost.
	s.readers.Wait()
	err := s.cmd.Wait()
	code := 0
	if s.cmd.ProcessState != nil {
		code = s.cmd.ProcessState.ExitCode()
	} else if err != nil {
		code = -1
	}
	s.mu.Lock()
	s.exited, s.exitCode, s.exitedAt = true, code, m.Now()
	atWork := s.atWorkLocked()
	s.mu.Unlock()
	close(s.gone)
	s.letGo()
	s.servers.remove()
	if atWork && CutOff(m.Ending) {
		return // for the Relay it is as if it still ran, until it finds the session gone
	}
	s.mu.Lock()
	s.told = true
	if c, ok := s.speaker.(*acp); ok {
		s.keepLocked(c.lines.left(nil)...)
	}
	s.keepLocked(s.untakenLocked()...)
	s.mu.Unlock()
	m.flush(s, true)
}
