package codingagent

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// maxSessions is how many Claude Code sessions stay open on one computer, idle
// ones too: each is a process that keeps its memory. A full computer ends the
// one that was idle the longest to make room. Its conversation is on disk, so
// the next message to it opens a new session that goes on with it.
const maxSessions = 12

// KeepCapability tells the Relay this Agent takes `keep_open` in
// agent_session_start and agent_session_input: the session waits for something,
// such as another agent's answer or a reminder, and is the last to make room.
const KeepCapability = "agent_session_keep_v1"

var errSessionEnded = errors.New("AGENT_SESSION_ENDED: the agent session has ended")

// closeWithin is how long a new session waits for the one that made room to be
// gone.
const closeWithin = 10 * time.Second

// makeRoom keeps a place for one more session, that of the run tag. Give it back
// with the session that opened, or with nil when none did. It refuses when every
// session is at work or waits for the person: those are never ended for another.
//
// A run has one session. The Relay opens another when it lost the one before, as
// when this computer was away for long. That one may still work in the same
// folder, so it is ended first, whatever it is at.
func (m *Manager) makeRoom(p protocol.Policy, tag string) (place func(*session), err error) {
	limit := maxSessions
	if p.BackgroundTaskLimit > 0 && p.BackgroundTaskLimit < limit {
		limit = p.BackgroundTaskLimit
	}
	m.mu.Lock()
	ending := m.endOthersLocked(tag, nil)
	for m.openLocked()+m.starting >= limit {
		s := m.endLongestIdleLocked()
		if s == nil {
			for _, s := range ending { // it would not be enough
				s.setEnding(false)
			}
			m.mu.Unlock()
			return nil, fmt.Errorf("BACKGROUND_TASK_LIMIT: this computer keeps at most %d agent sessions open at once, and each of them is working or waiting for an answer", limit)
		}
		ending = append(ending, s)
	}
	m.starting++
	m.mu.Unlock()
	m.end(ending)
	return func(s *session) {
		if s != nil {
			s.letGo = m.Hold(s.id, s.cmd.Process.Pid)
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		m.starting--
		if s != nil {
			m.opens++
			s.number = m.opens
			m.sessions[s.id] = s
			for _, other := range m.endOthersLocked(tag, s) { // opened in the meantime
				go terminateTree(other.cmd)
			}
		}
	}, nil
}

// heldByNobody is for a Manager without an Agent.
func heldByNobody(string, int) (letGo func()) { return func() {} }

// IsRun tells the tag of a coding agent's run from the other names of the Relay's.
func IsRun(tag string) bool { return runTag.MatchString(tag) }

// endOthersLocked marks the sessions of a run as ending, except one.
func (m *Manager) endOthersLocked(tag string, except *session) (others []*session) {
	for _, s := range m.sessions {
		if s.tag != tag || s == except {
			continue
		}
		s.mu.Lock()
		if !s.exited && !s.ending {
			s.ending = true
			others = append(others, s)
		}
		s.mu.Unlock()
	}
	return others
}

// openLocked counts the sessions that hold a place.
func (m *Manager) openLocked() (open int) {
	for _, s := range m.sessions {
		s.mu.Lock()
		if !s.exited && !s.ending {
			open++
		}
		s.mu.Unlock()
	}
	return open
}

// endLongestIdleLocked marks the free session that was idle the longest as
// ending, one the Relay asked to keep open only after all others, or returns nil
// when none is free.
func (m *Manager) endLongestIdleLocked() *session {
	type candidate struct {
		session *session
		since   time.Time
		keep    bool
	}
	var all []candidate
	for _, s := range m.sessions {
		s.mu.Lock()
		all = append(all, candidate{s, s.lastActive, s.keep})
		s.mu.Unlock()
	}
	slices.SortFunc(all, func(a, b candidate) int {
		if a.keep != b.keep {
			if b.keep {
				return -1
			}
			return 1
		}
		return a.since.Compare(b.since)
	})
	now := m.Now()
	for _, c := range all {
		if c.session.endIfFree(now) {
			return c.session
		}
	}
	return nil
}

// endIfFree decides and marks in one step: no message can reach the session in
// between, and one that comes later is told that it has ended.
func (s *session) endIfFree(now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.exited || s.ending || !s.activity.free(now.Sub(s.lastActive)) {
		return false
	}
	s.ending = true
	return true
}

// setKeep does not count as using the session.
func (s *session) setKeep(keep bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.exited || s.ending {
		return errSessionEnded
	}
	s.keep = keep
	return nil
}

func (s *session) setEnding(ending bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ending = ending
}

// end stops sessions and waits for them to be gone, so that the next one has
// the memory they held.
func (m *Manager) end(sessions []*session) {
	limit := time.After(closeWithin)
	for _, s := range sessions {
		go terminateTree(s.cmd)
	}
	for _, s := range sessions {
		select {
		case <-s.gone:
		case <-limit:
			return
		}
	}
}
