package codingagent

import (
	"encoding/json"
	"maps"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/policy"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// acpLooks is how many programs are looked at at once.
const acpLooks = 3

// acpLook opens a program as for a session (`look` in agent_session_start) and ends
// it as soon as it is ready: its answers up to there say whether it is installed and
// signed in, which version it is, and what models and modes it has. It takes no place
// among the sessions, and nothing of it is pushed.
func (m *Manager) acpLook(args map[string]any, p protocol.Policy) (any, error) {
	cwd, err := policy.Enforce(str(args, "cwd"), p, true)
	if err != nil {
		return nil, err
	}
	agent, err := m.acpStart(args, cwd, p)
	if err != nil {
		return nil, err
	}
	select {
	case m.looks <- struct{}{}:
		defer func() { <-m.looks }()
	case <-time.After(agent.within):
		return nil, &acpFailure{Step: "start", Message: "this computer looks at other agents at the moment"}
	}
	agent.cmd.Dir = cwd
	prepare(agent.cmd)
	s := &session{id: newID()}
	if err = m.run(s, agent, func(s *session) {
		if s != nil {
			s.letGo = m.Hold(s.id, s.cmd.Process.Pid)
		}
	}); err != nil {
		return nil, err
	}
	if err = m.ready(s, agent.opened, m.write(s, s.speaker.opening()...)); err != nil {
		return nil, err
	}
	s.mu.Lock()
	answers := maps.Clone(s.speaker.(*acp).answers)
	s.mu.Unlock()
	s.endNow()
	return map[string]any{"answers": map[string]json.RawMessage(answers)}, nil
}
