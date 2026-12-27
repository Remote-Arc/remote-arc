// Package codingagent keeps a person's coding agent (Claude Code or Codex)
// running on their computer for Agent Orchestration: one process per
// conversation, with stdin kept open so the next message and the answer to a
// permission question reach the same process, and every line about its work
// pushed to the Relay as it arrives. The process is started directly, never
// through a shell: the person's words, the permission rules and the session id
// are arguments or stdin lines, never parts of a command line.
package codingagent

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/yaohuangguan/remote-arc/packages/execution-core/policy"
	"github.com/yaohuangguan/remote-arc/packages/execution-core/protocol"
)

// Tools are the Relay-only tools this package answers. The Relay calls them
// for the Dashboard; AI clients never see them.
var Tools = []string{"agent_session_start", "agent_session_input", "agent_session_read", "agent_session_stop"}

// Event is pushed to the Relay over the Agent's connection: the lines a
// session printed since From, and its exit once it has ended.
type Event struct {
	Type     string   `json:"type"`
	Session  string   `json:"session"`
	Tag      string   `json:"tag"`
	From     int      `json:"from"`
	Lines    []string `json:"lines"`
	Exited   bool     `json:"exited,omitempty"`
	ExitCode *int     `json:"exit_code,omitempty"`
	Stderr   string   `json:"stderr,omitempty"`
	// Unread are the messages that were not read by the last of these lines.
	Unread []string `json:"unread,omitempty"`
}

const (
	maxLines     = 4000             // lines kept per session for a Relay that missed a push
	maxLine      = 64 << 20         // the longest line read from the agent: Codex repeats a whole conversation in one
	maxPrompt    = 100_000          // the longest message
	idleLimit    = 2 * time.Hour    // a session nobody used for this long is stopped
	busyLimit    = 12 * time.Hour   // and one at work, or waiting for the person, that was quiet this long
	keepExited   = 10 * time.Minute // an ended session can still be read this long
	stderrKeep   = 4000
	eventsBuffer = 256
)

var (
	runTag = regexp.MustCompile(`^ar_[0-9a-f]{12}$`)
	// A model alias or name.
	modelName   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,79}$`)
	errBehavior = errors.New("behavior must be allow or deny")
)

type session struct {
	mu         sync.Mutex
	id, tag    string
	number     int // which one it was on this computer
	cmd        *exec.Cmd
	stdin      io.WriteCloser
	lines      []string // lines[i] is line base+i
	base       int
	pushed     int // lines up to here were pushed
	exited     bool
	exitCode   int
	stderr     string
	lastActive time.Time
	exitedAt   time.Time
	flushing   bool
	pushedAt   time.Time
	// readers finish once the process's stdout and stderr are drained.
	readers  sync.WaitGroup
	servers  *sessionServers // the file is removed when the session ends (servers.go)
	activity activity        // whether it is at work (activity.go)
	speaker  speaker         // how it is spoken to
	ending   bool            // it makes room for another (room.go)
	keep     bool            // the last to make room
	gone     chan struct{}   // closed once its process has ended
	letGo    func()          // its process no longer ends with this Agent
	opening  bool            // the Relay does not know it yet, so it hears nothing of it
}

func (s *session) next() int { return s.base + len(s.lines) }

// Manager holds the sessions on this computer.
type Manager struct {
	mu       sync.Mutex
	sessions map[string]*session
	starting int // places taken by sessions that are being opened (room.go)
	opens    int // how many were opened
	events   chan Event
	pace     time.Duration // between two pushes of a session (pace.go)
	// Command makes the process for an agent; tests replace it.
	Command func(name string, args ...string) *exec.Cmd
	Now     func() time.Time
	Hold    func(name string, pid int) (letGo func()) // ends it with this Agent (lifeline)
}

func New() *Manager {
	m := &Manager{sessions: map[string]*session{}, events: make(chan Event, eventsBuffer), pace: pushEvery, Command: exec.Command, Now: time.Now, Hold: heldByNobody}
	go m.janitor()
	return m
}

// Events delivers the pushes for the Relay.
func (m *Manager) Events() <-chan Event { return m.events }

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "as_" + hex.EncodeToString(b)
}

func str(args map[string]any, key string) string {
	if v, ok := args[key].(string); ok {
		return v
	}
	return ""
}

// Call answers one of Tools.
func (m *Manager) Call(tool string, args map[string]any, p protocol.Policy) (any, error) {
	switch tool {
	case "agent_session_start":
		return m.start(args, p)
	case "agent_session_input":
		return m.input(args)
	case "agent_session_read":
		return m.read(args)
	case "agent_session_stop":
		return m.stop(args)
	}
	return nil, fmt.Errorf("unknown agent session tool %q", tool)
}

func (m *Manager) start(args map[string]any, p protocol.Policy) (any, error) {
	tag, prompt, model := str(args, "tag"), str(args, "prompt"), str(args, "model")
	if !runTag.MatchString(tag) {
		return nil, errors.New("agent_session_start needs a run tag")
	}
	if strings.TrimSpace(prompt) == "" || len(prompt) > maxPrompt {
		return nil, fmt.Errorf("the message must be 1 to %d characters", maxPrompt)
	}
	first, err := incomingMessage(args, "prompt")
	if err != nil {
		return nil, err
	}
	if model != "" && !modelName.MatchString(model) {
		return nil, errors.New("agent_session_start needs a model name of letters, digits and . _ : -")
	}
	cwd, err := policy.Enforce(str(args, "cwd"), p, true)
	if err != nil {
		return nil, err
	}
	id := newID()
	var agent *agentStart
	switch name := str(args, "agent"); name {
	case "claude":
		agent, err = m.claudeStart(args, id)
	case "codex":
		agent, err = m.codexStart(args, cwd)
	default:
		return nil, fmt.Errorf("agent_session_start runs Claude Code and Codex, not %q", name)
	}
	if err != nil {
		return nil, err
	}
	agent.cmd.Dir = cwd
	prepare(agent.cmd)
	place, err := m.makeRoom(p, tag) // the last thing that can refuse it (room.go)
	if err != nil {
		agent.servers.remove()
		return nil, err
	}
	stdin, stdout, stderr, err := agent.launch()
	if err != nil {
		place(nil)
		agent.servers.remove()
		return nil, err
	}
	s := &session{id: id, tag: tag, servers: agent.servers, cmd: agent.cmd, stdin: stdin, lastActive: m.Now(), gone: make(chan struct{}), keep: args["keep_open"] == true}
	s.speaker, s.opening = agent.speaker(&s.activity), agent.opened != nil
	place(s)
	s.readers.Add(2)
	go func() { defer s.readers.Done(); m.readOut(s, stdout) }()
	go func() { defer s.readers.Done(); m.readErr(s, stderr) }()
	go m.wait(s)
	if err := m.write(s, s.speaker.opening()...); err != nil {
		return nil, err
	}
	if _, err := m.say(s, first); err != nil {
		return nil, err
	}
	if err := m.opened(s, agent.opened); err != nil {
		return nil, err
	}
	return map[string]any{"session": s.id, "pid": agent.cmd.Process.Pid}, nil
}

// opened waits until the agent has its conversation. One that cannot is ended,
// and the Relay hears it from this call alone: it then runs the turn as a
// process of its own, as before there were sessions.
func (m *Manager) opened(s *session, opened <-chan error) (err error) {
	if opened == nil {
		return nil
	}
	select {
	case err = <-opened:
	case <-s.gone:
		s.mu.Lock()
		err = fmt.Errorf("it ended with %d. %s", s.exitCode, s.stderr)
		s.mu.Unlock()
	case <-time.After(openWithin):
		err = errors.New("it did not answer")
	}
	if err != nil {
		m.mu.Lock()
		delete(m.sessions, s.id)
		m.mu.Unlock()
		terminateTree(s.cmd)
		return fmt.Errorf("AGENT_SESSION_UNAVAILABLE: this agent cannot hold a session open here: %w", err)
	}
	s.mu.Lock()
	s.opening = false
	exited := s.exited
	s.mu.Unlock()
	m.flush(s, exited)
	return nil
}

func (m *Manager) get(args map[string]any) (*session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.sessions[str(args, "session")]
	if tag := str(args, "tag"); s == nil && str(args, "session") == "" && tag != "" {
		for _, one := range m.sessions {
			if one.tag == tag && (s == nil || one.number > s.number) {
				s = one // the last one of that run
			}
		}
	}
	if s == nil {
		return nil, errors.New("AGENT_SESSION_NOT_FOUND: this computer has no such agent session, for example after the Agent restarted")
	}
	return s, nil
}

// input sends a message, at any time (messages.go), the answer to a permission
// question, or an interrupt.
func (m *Manager) input(args map[string]any) (any, error) {
	s, err := m.get(args)
	if err != nil {
		return nil, err
	}
	keep, keeps := args["keep_open"].(bool)
	out := map[string]any{"ok": true}
	switch {
	case str(args, "message") != "":
		in, invalid := incomingMessage(args, "message")
		if invalid != nil {
			return nil, invalid
		}
		if len(in.text) > maxPrompt {
			return nil, fmt.Errorf("the message must be at most %d characters", maxPrompt)
		}
		var state string
		if state, err = m.say(s, in); in.id != "" {
			out["message_id"], out["state"] = in.id, state
		}
	case str(args, "request_id") != "":
		err = m.tell(s, func() ([]any, error) { return s.speaker.answer(args) })
	case args["interrupt"] == true:
		err = m.tell(s, func() ([]any, error) { return s.speaker.interrupt(), nil })
	case !keeps:
		return nil, errors.New("agent_session_input needs a message, an answer or an interrupt")
	}
	if err == nil && keeps {
		err = s.setKeep(keep) // the session is the last to make room, or no longer (room.go)
	}
	if err != nil {
		return nil, err
	}
	return out, nil
}

// read returns the lines from a sequence number on, for a Relay that missed a
// push. One that never heard whether a session opened finds it by the run's tag.
func (m *Manager) read(args map[string]any) (any, error) {
	if _, ok := args["message_ids"]; ok {
		return readMessages(args)
	}
	s, err := m.get(args)
	if err != nil {
		return nil, err
	}
	from := 0
	if v, ok := args["from"].(float64); ok && v > 0 {
		from = int(v)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	start := from
	if start < s.base {
		start = s.base
	}
	lines := []string{}
	if start < s.next() {
		lines = append(lines, s.lines[start-s.base:]...)
	}
	out := map[string]any{"session": s.id, "from": start, "lines": lines, "next": s.next(), "running": !s.exited, "missed": from < s.base, "turn": s.activity.turn}
	if !s.exited {
		out["unread"] = append([]string{}, s.activity.unread()...)
	} else {
		out["exit_code"] = s.exitCode
		out["stderr"] = s.stderr
	}
	return out, nil
}

func (m *Manager) stop(args map[string]any) (any, error) {
	s, err := m.get(args)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	exited := s.exited
	s.mu.Unlock()
	if !exited {
		terminateTree(s.cmd)
	}
	return map[string]any{"stopped": true}, nil
}

// keepLocked adds lines to those the Relay is sent and can read again.
func (s *session) keepLocked(lines ...string) {
	s.lines = append(s.lines, lines...)
	if drop := len(s.lines) - maxLines; drop > 0 {
		s.lines = s.lines[drop:]
		s.base += drop
		s.pushed = max(s.pushed, s.base)
	}
}

func (m *Manager) readOut(s *session, out io.Reader) {
	scanner := bufio.NewScanner(out)
	scanner.Buffer(make([]byte, 64<<10), maxLine)
	for scanner.Scan() {
		line := scanner.Text()
		if strings.TrimSpace(line) == "" {
			continue
		}
		s.mu.Lock()
		s.lastActive = m.Now()
		lines, back := s.speaker.hear(line)
		s.keepLocked(lines...)
		_ = m.writeLocked(s, back...)
		if s.activity.turned {
			s.activity.turned = false
			_ = m.passLocked(s)
		}
		schedule := !s.flushing && len(lines) > 0
		s.flushing = s.flushing || schedule
		wait := m.untilPushLocked(s)
		s.mu.Unlock()
		if schedule {
			time.AfterFunc(wait, func() { m.flush(s, false) })
		}
	}
	// A line over the limit stops the scanner: keep reading, so the agent never
	// blocks on a full pipe and its end is still seen.
	_, _ = io.Copy(io.Discard, out)
}

func (m *Manager) readErr(s *session, errOut io.Reader) {
	buf := make([]byte, 4096)
	for {
		n, err := errOut.Read(buf)
		if n > 0 {
			s.mu.Lock()
			s.stderr += string(buf[:n])
			if len(s.stderr) > stderrKeep {
				s.stderr = s.stderr[len(s.stderr)-stderrKeep:]
			}
			s.mu.Unlock()
		}
		if err != nil {
			return
		}
	}
}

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
	s.keepLocked(s.untakenLocked()...)
	s.mu.Unlock()
	close(s.gone)
	s.letGo()
	s.servers.remove()
	m.flush(s, true)
}

// flush pushes the lines printed since the last push; a full queue drops the
// push, and the Relay reads what it missed with agent_session_read.
func (m *Manager) flush(s *session, final bool) {
	s.mu.Lock()
	s.flushing = false
	if s.opening {
		s.mu.Unlock()
		return
	}
	from := s.pushed
	if from < s.base {
		from = s.base
	}
	lines := append([]string{}, s.lines[from-s.base:]...) // never null: the end may bring none
	s.pushed, s.pushedAt = s.next(), time.Now()
	event := Event{Type: "agent_session_events", Session: s.id, Tag: s.tag, From: from, Lines: lines}
	if !s.exited {
		event.Unread = s.activity.unread()
	}
	if final {
		code := s.exitCode
		event.Exited, event.ExitCode, event.Stderr = true, &code, s.stderr
	}
	s.mu.Unlock()
	if len(lines) == 0 && !final {
		return
	}
	select {
	case m.events <- event:
	default:
	}
}

func (m *Manager) janitor() {
	for range time.Tick(time.Minute) {
		m.sweep()
	}
}

// sweep forgets sessions that ended a while ago and stops ones nobody used for long.
func (m *Manager) sweep() {
	now := m.Now()
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, s := range m.sessions {
		s.mu.Lock()
		forgotten := s.exited && now.Sub(s.exitedAt) > keepExited
		unused := !s.exited && s.unusedLocked(now)
		s.mu.Unlock()
		if forgotten {
			delete(m.sessions, id)
		} else if unused {
			go terminateTree(s.cmd)
		}
	}
}

// unusedLocked reports whether the session was quiet for too long. One at work or
// waiting for the person may be for longer: a test that prints nothing for hours, or a
// question that waits for the morning.
func (s *session) unusedLocked(now time.Time) bool {
	quiet := now.Sub(s.lastActive)
	return quiet > busyLimit || quiet > idleLimit && s.activity.free(quiet)
}

// StopAll stops every session, when the Agent shuts down.
func (m *Manager) StopAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, s := range m.sessions {
		s.mu.Lock()
		exited := s.exited
		s.mu.Unlock()
		if !exited {
			terminateTree(s.cmd)
		}
	}
}
