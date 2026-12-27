package codingagent

import (
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// atWork opens a session whose turn waits for the person, or that has replied.
func atWork(t *testing.T, m *Manager, prompt string) *session {
	t.Helper()
	started, err := m.Call("agent_session_start", map[string]any{"agent": "claude", "tag": "ar_0123456789ab", "mode": "acceptEdits",
		"session_ref": "0d5a6f2e-1111-4a5b-8c6d-000000000001", "cwd": t.TempDir(), "turn": 1.0, "message_id": firstID, "prompt": prompt}, protocol.Policy{})
	if err != nil {
		t.Fatal(err)
	}
	s, err := m.get(map[string]any{"session": started.(map[string]any)["session"]})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { terminateTree(s.cmd); <-s.gone })
	want := map[bool]string{true: "can_use_tool", false: `"result"`}[prompt == "run the tests"]
	events(t, m, func(lines []string, _ Event) bool { return contains(lines, want) })
	return s
}

// endsBySomebody ends the coding agent as the system does, and waits until it is gone.
func endsBySomebody(s *session) time.Time {
	terminateTree(s.cmd)
	<-s.gone
	return time.Now()
}

func runs(t *testing.T, m *Manager, s *session) bool {
	t.Helper()
	read, err := m.Call("agent_session_read", map[string]any{"session": s.id}, protocol.Policy{})
	if err != nil {
		t.Fatal(err)
	}
	return read.(map[string]any)["running"].(bool)
}

func exited(_ []string, e Event) bool { return e.Exited }

func TestOneThatFailsIsReportedOnceThisAgentIsSeenToStay(t *testing.T) {
	m := fake(t)
	m.Ending = make(chan struct{})
	s := atWork(t, m, "run the tests")
	gone := endsBySomebody(s)
	if !runs(t, m, s) {
		t.Error("a Relay that asks was told before anybody knew why it ended")
	}
	events(t, m, exited)
	if took := time.Since(gone); took < EndsWithin/2 {
		t.Errorf("it was reported after %s", took)
	}
	if runs(t, m, s) {
		t.Error("a Relay that asks hears that it runs")
	}
}

func TestNothingIsSaidOfOneThatEndsWithThisAgent(t *testing.T) {
	for name, order := range map[string]func(end func(), s *session){
		"this Agent first":       func(end func(), s *session) { end(); endsBySomebody(s) },
		"the coding agent first": func(end func(), s *session) { endsBySomebody(s); time.Sleep(EndsWithin / 4); end() },
	} {
		t.Run(name, func(t *testing.T) {
			m, ending := fake(t), make(chan struct{})
			m.Ending = ending
			s := atWork(t, m, "run the tests")
			order(func() { close(ending) }, s)
			select {
			case e := <-m.Events():
				t.Errorf("the Relay was told %+v", e)
			case <-time.After(2 * EndsWithin):
			}
			if !runs(t, m, s) {
				t.Error("a Relay that asks was told that it ended")
			}
		})
	}
}

func TestOneThatIsMeantToEndOrHasRepliedIsReportedAtOnce(t *testing.T) {
	m := fake(t)
	m.Ending = make(chan struct{})
	soon := func(what string, end func(s *session), prompt string) {
		s := atWork(t, m, prompt)
		end(s)
		<-s.gone
		gone := time.Now()
		events(t, m, exited)
		if took := time.Since(gone); took > EndsWithin/2 {
			t.Errorf("%s was reported after %s", what, took)
		}
	}
	soon("one that was stopped", func(s *session) {
		if _, err := m.Call("agent_session_stop", map[string]any{"session": s.id}, protocol.Policy{}); err != nil {
			t.Fatal(err)
		}
	}, "run the tests")
	soon("one that had replied", func(s *session) { endsBySomebody(s) }, "hello")
}
