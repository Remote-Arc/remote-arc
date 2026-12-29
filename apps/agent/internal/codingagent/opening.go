package codingagent

import (
	"errors"
	"fmt"
	"time"
)

// run starts the agent's process for a session and listens to it. place takes the
// session once there is one, or nil.
func (m *Manager) run(s *session, agent *agentStart, place func(*session)) error {
	stdin, stdout, stderr, err := agent.launch()
	if err != nil {
		place(nil)
		agent.servers.remove()
		return err
	}
	s.servers, s.cmd, s.stdin, s.lastActive, s.gone = agent.servers, agent.cmd, stdin, m.Now(), make(chan struct{})
	s.speaker, s.opening, s.within, s.secrets = agent.speaker(&s.activity), true, agent.within, agent.secrets
	place(s)
	s.readers.Add(2)
	go func() { defer s.readers.Done(); m.readOut(s, stdout) }()
	go func() { defer s.readers.Done(); m.readErr(s, stderr) }()
	go m.wait(s)
	return nil
}

// opened waits until the agent has its conversation. One that cannot is ended,
// and the Relay hears it from this call alone: it then runs the turn as a
// process of its own, as before there were sessions. unsaid is why it could not
// even be spoken to: mostly it has ended by then, and its last words say why.
func (m *Manager) opened(s *session, opened <-chan error, unsaid error) error {
	if err := m.ready(s, opened, unsaid); err != nil {
		return err
	}
	s.mu.Lock()
	s.opening = false
	told := s.told
	s.mu.Unlock()
	m.flush(s, told)
	return nil
}

// ready is opened without a word to the Relay.
func (m *Manager) ready(s *session, opened <-chan error, unsaid error) (err error) {
	wait := openWithin
	if s.within > 0 {
		wait = s.within
	}
	if unsaid != nil {
		opened, wait = nil, endsWithin
	}
	if opened != nil || unsaid != nil {
		select {
		case err = <-opened:
		case <-s.gone:
			s.mu.Lock()
			err = fmt.Errorf("it ended with %d. %s", s.exitCode, s.stderr)
			s.mu.Unlock()
		case <-time.After(wait):
			if err = unsaid; err == nil {
				err = errors.New("it did not answer")
			}
		}
	}
	if err != nil {
		m.mu.Lock()
		delete(m.sessions, s.id)
		m.mu.Unlock()
		s.mu.Lock()
		if c, ok := s.speaker.(*acp); ok {
			err = c.refused(err, s) // before it is ended, which it may have words about
		} else {
			err = fmt.Errorf("AGENT_SESSION_UNAVAILABLE: this agent cannot hold a session open here: %w", err)
		}
		s.mu.Unlock()
		terminateTree(s.cmd)
	}
	return err
}
