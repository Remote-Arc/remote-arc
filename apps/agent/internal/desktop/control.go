package desktop

// Shared control (Live Desktop): the owner and Remote Arc's AI use the
// computer at the same time, each with their own pointer. The owner's input
// from the Dashboard or the phone goes straight to the system pointer and
// keyboard, while the AI keeps working; an AI click borrows the system
// pointer for a moment and puts it back (act.go). The Relay authorizes every
// viewer and gives each one an input session; this file enforces it again:
//
//   - Input is accepted only in sequence order per session; a stale or
//     replayed message is dropped. A locked computer never receives remote
//     input. Every other window does, password managers and the system's
//     security prompts included: this is the owner's own computer, which
//     they also see in full (protected.go). No AI ever reaches those.
//   - When a viewer leaves, every key and button it held is released.
//   - The owner can pause the AI (ai_pause.go).
//
// The computer can take long over one input, or not come back from it. What
// sends input waits for that, and so does an AI's desktop action (aiTurn). The
// loop that reads from the Relay, a pause and the end of a connection never do.

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

// InputRefusedType tells one viewer why its input was not sent.
const InputRefusedType = "desktop_input_refused"

const (
	maxRemoteText   = 500
	maxRemoteScroll = 10
	maxSessionID    = 64
	// maxInputSessions bounds the viewers the Agent tracks; the Relay allows two.
	maxInputSessions = 4
	// remoteActiveFor is how long after a viewer's input frames stay faster.
	remoteActiveFor = 5 * time.Second
	// inputQueueSize bounds viewer input waiting to be sent; more is refused.
	inputQueueSize = 64
)

type inputSession struct {
	lastSeq int64
	seen    time.Time
	keys    map[string]bool
	buttons map[string]bool
}

type controlState struct {
	// out carries control changes to the viewers.
	out chan map[string]any
	// queue runs viewer input in order, off the Relay connection's read loop
	// (control_queue.go).
	queue *inputQueue
	// generation changes when the Relay connection ends, so input queued
	// before that is never sent after its keys were released.
	generation atomic.Int64
	// paused is the number of the pause the AI is under, 0 for none, and
	// pauses counts them (ai_pause.go).
	paused, pauses atomic.Int64
	// mark keeps the pause on disk; nil when nothing does (pause_mark.go).
	mark atomic.Pointer[pauseMark]

	// sending is held while a viewer's input goes to the computer, for as long
	// as the computer takes. Only what sends input and an AI's action before it
	// begins (aiTurn) may wait for it.
	sending  sync.Mutex
	sessions map[string]*inputSession

	// mu is held for a moment, to read or set the fields below or to keep two
	// messages in order, and never while the computer is asked for anything.
	mu sync.Mutex
	// lastRemote is when a viewer last sent input, which speeds up frames;
	// lastRemoteAct when it last clicked, pressed a key, typed or scrolled,
	// which stops an AI's batch of actions (batch.go).
	lastRemote    time.Time
	lastRemoteAct time.Time
}

// keyboardWindowLister is a platform that can list the windows, with the one
// keys go to in front, faster than Windows: a Mac reads it in-process,
// where its Windows runs a script (mac_front_darwin.go). An AI's batch of
// actions checks where its keys go with it (batch.go).
type keyboardWindowLister interface {
	KeyboardWindows() ([]Window, error)
}

// ownerSender is a platform with a faster path for the owner's own input
// from a viewer. The checks that stop an AI's action when the person moves
// the pointer are not needed for the person's own input (macOS).
type ownerSender interface {
	SendOwner(steps []Step) (int, error)
}

// sendOwner sends a viewer's input, which nothing stops part way.
func sendOwner(p platform, steps []Step) {
	if owner, ok := p.(ownerSender); ok {
		_, _ = owner.SendOwner(steps)
		return
	}
	_, _ = p.Send(steps, func() bool { return false })
}

// ControlMessages are control changes for the Relay to pass to viewers.
func (m *Manager) ControlMessages() <-chan map[string]any { return m.ctl.out }

// emitControl queues a control message, or drops it when nobody takes them.
func (m *Manager) emitControl(msg map[string]any) {
	select {
	case m.ctl.out <- msg:
	default:
	}
}

// remoteActive reports whether the owner used the computer from a viewer in
// the last few seconds.
func (m *Manager) remoteActive() bool {
	m.ctl.mu.Lock()
	defer m.ctl.mu.Unlock()
	return !m.ctl.lastRemote.IsZero() && m.now().Sub(m.ctl.lastRemote) < remoteActiveFor
}

// QueueInput sends a viewer's input, or ends its session when end is set, in
// order and without holding up the caller: a long text, or a computer slower
// than the mouse, never delays the Relay connection's other messages. Moves
// waiting their turn collapse into the newest (control_queue.go). A full
// queue refuses other input, but always takes an end.
func (m *Manager) QueueInput(session string, seq int64, event map[string]any, end bool) {
	if m == nil {
		return
	}
	job := &inputJob{session: session, seq: seq, event: event, end: end, generation: m.ctl.generation.Load()}
	if m.ctl.queue.add(job) {
		return
	}
	m.emitControl(map[string]any{"type": InputRefusedType, "session": session, "error": ErrInvalidRequest + ": input is arriving faster than the computer can take it; it was dropped."})
}

func (m *Manager) runInput(job *inputJob) {
	switch {
	case job.released != nil:
		m.releaseAll()
		close(job.released)
	case job.end:
		m.EndInput(job.session)
	default:
		m.remoteInput(job.session, job.seq, job.event, job.generation)
	}
}

// EndInput releases every key and button a viewer held, when it leaves.
func (m *Manager) EndInput(session string) {
	if m == nil {
		return
	}
	m.ctl.sending.Lock()
	defer m.ctl.sending.Unlock()
	if s := m.ctl.sessions[session]; s != nil {
		m.releaseLocked(s)
		delete(m.ctl.sessions, session)
	}
}

// EndAllInput releases everything every viewer held, when the Relay
// connection drops. It does not wait for the computer: the release takes its
// turn after the input being sent, and before anything a viewer of the next
// connection sends, whose keys it so never touches. What the viewers sent and
// is still waiting is dropped. The channel is closed once all is released.
func (m *Manager) EndAllInput() <-chan struct{} {
	m.ctl.generation.Add(1)
	return m.ctl.queue.releaseAll()
}

func (m *Manager) releaseAll() {
	m.ctl.sending.Lock()
	defer m.ctl.sending.Unlock()
	for id, s := range m.ctl.sessions {
		m.releaseLocked(s)
		delete(m.ctl.sessions, id)
	}
}

func (m *Manager) releaseLocked(s *inputSession) {
	steps := []Step{}
	for key := range s.keys {
		steps = append(steps, Step{Kind: StepKeyUp, Key: key})
	}
	for button := range s.buttons {
		steps = append(steps, Step{Kind: StepButtonUp, Button: button})
	}
	s.keys, s.buttons = map[string]bool{}, map[string]bool{}
	if len(steps) > 0 {
		p := m.p
		if own, _ := m.ownInput(); own != nil {
			p = own
		}
		// One by one: what the computer refuses must not keep the rest down.
		for _, step := range steps {
			sendOwner(p, []Step{step})
		}
	}
}

// sessionLocked finds or starts a viewer's input session, forgetting the
// least recently used one beyond the limit.
func (m *Manager) sessionLocked(id string) *inputSession {
	if m.ctl.sessions == nil {
		m.ctl.sessions = map[string]*inputSession{}
	}
	if s := m.ctl.sessions[id]; s != nil {
		return s
	}
	if len(m.ctl.sessions) >= maxInputSessions {
		oldest := ""
		for key, s := range m.ctl.sessions {
			if oldest == "" || s.seen.Before(m.ctl.sessions[oldest].seen) {
				oldest = key
			}
		}
		m.releaseLocked(m.ctl.sessions[oldest])
		delete(m.ctl.sessions, oldest)
	}
	s := &inputSession{keys: map[string]bool{}, buttons: map[string]bool{}}
	m.ctl.sessions[id] = s
	return s
}

// RemoteInput sends one input event from a viewer's session. seq must grow
// within the session; anything stale or replayed is dropped.
func (m *Manager) RemoteInput(session string, seq int64, event map[string]any) {
	m.remoteInput(session, seq, event, -1)
}

// remoteInput is RemoteInput for input queued in a given connection
// generation (-1 for any): input from a connection that ended is dropped.
func (m *Manager) remoteInput(session string, seq int64, event map[string]any, generation int64) {
	if m == nil || session == "" || len(session) > maxSessionID || seq <= 0 {
		return
	}
	// While the owner's own session shows beside another person's, input
	// goes to it (own_session.go).
	own, ownErr := m.ownInput()
	if own == nil && ownErr == nil && (m.p.Ready() != nil || m.p.Start() != nil) {
		return
	}
	m.ctl.sending.Lock()
	defer m.ctl.sending.Unlock()
	if generation >= 0 && generation != m.ctl.generation.Load() {
		return
	}
	s := m.sessionLocked(session)
	if seq <= s.lastSeq {
		return
	}
	s.lastSeq, s.seen = seq, m.now()
	kind, _ := event["kind"].(string)
	m.noteRemote(s.seen, kind != "move")
	refuse := func(err error) {
		m.emitControl(map[string]any{"type": InputRefusedType, "session": session, "error": err.Error()})
	}
	p := m.p
	switch reason := m.lockReason(); {
	case ownErr != nil:
		refuse(ownErr)
		return
	case own != nil:
		p = own
	case m.ownWanted(reason):
		refuse(fail(ErrLocked, "another person is using this computer's screen. Use Unlock in Live Desktop to open your own screen beside theirs."))
		return
	case reason != "":
		refuse(remoteLockedError(reason, m.Unlockable(), m.loginWindowHelper() != nil))
		return
	}
	steps, err := m.remoteStepsLocked(p, s, event)
	if err != nil {
		refuse(err)
		return
	}
	if len(steps) > 0 {
		sendOwner(p, steps)
	}
}

// noteRemote records that a viewer used the computer at that moment; acted
// is false when it only moved the pointer.
func (m *Manager) noteRemote(at time.Time, acted bool) {
	m.ctl.mu.Lock()
	defer m.ctl.mu.Unlock()
	m.ctl.lastRemote = at
	if acted {
		m.ctl.lastRemoteAct = at
	}
}

// remoteStepsLocked turns one viewer event into input steps. Points are
// fractions (0 to 1) of the display the viewer saw.
func (m *Manager) remoteStepsLocked(p platform, s *inputSession, event map[string]any) ([]Step, error) {
	kind, _ := event["kind"].(string)
	switch kind {
	case "key":
		name, _ := event["key"].(string)
		keys, err := parseKeys(name)
		if err != nil || len(keys) != 1 {
			return nil, fail(ErrInvalidRequest, "one key at a time")
		}
		down, _ := event["down"].(bool)
		if !down {
			delete(s.keys, keys[0])
			return []Step{{Kind: StepKeyUp, Key: keys[0]}}, nil
		}
		s.keys[keys[0]] = true
		return []Step{{Kind: StepKeyDown, Key: keys[0]}}, nil
	case "text":
		text, _ := event["text"].(string)
		if text == "" || len([]rune(text)) > maxRemoteText {
			return nil, fail(ErrInvalidRequest, fmt.Sprintf("text must be 1 to %d characters", maxRemoteText))
		}
		return textSteps(text), nil
	case "move", "down", "up", "click", "scroll":
	default:
		return nil, fail(ErrInvalidRequest, "unknown input "+kind)
	}
	x, y, err := remotePoint(p, event)
	if err != nil {
		return nil, err
	}
	move := Step{Kind: StepMove, X: x, Y: y}
	button, _ := event["button"].(string)
	if button == "" {
		button = "left"
	}
	if button != "left" && button != "right" && button != "middle" {
		return nil, fail(ErrInvalidRequest, "button must be left, right or middle")
	}
	switch kind {
	case "move":
		return []Step{move}, nil
	case "up":
		delete(s.buttons, button)
		return []Step{move, {Kind: StepButtonUp, Button: button}}, nil
	case "scroll":
		dx, dy := clampWheel(event["dx"]), clampWheel(event["dy"])
		if dx == 0 && dy == 0 {
			return nil, nil
		}
		return []Step{move, {Kind: StepWheel, DX: dx, DY: dy}}, nil
	}
	if kind == "down" {
		s.buttons[button] = true
		return []Step{move, {Kind: StepButtonDown, Button: button}}, nil
	}
	count := 1
	if n, _ := event["count"].(float64); n == 2 {
		count = 2
	}
	return clickSteps(x, y, button, count), nil
}

func clampWheel(value any) int {
	n, _ := value.(float64)
	return max(-maxRemoteScroll, min(maxRemoteScroll, int(n)))
}

// remotePoint maps a viewer's fraction of a display to a physical point.
func remotePoint(p platform, event map[string]any) (int, int, error) {
	fx, xok := event["x"].(float64)
	fy, yok := event["y"].(float64)
	if !xok || !yok || fx < 0 || fx > 1 || fy < 0 || fy > 1 {
		return 0, 0, fail(ErrInvalidRequest, "x and y must be fractions of the screen from 0 to 1")
	}
	displays, err := p.Displays()
	if err != nil || len(displays) == 0 {
		return 0, 0, fmt.Errorf("could not list displays: %v", err)
	}
	index, _ := event["display"].(float64)
	if index < 0 || int(index) >= len(displays) || index != float64(int(index)) {
		return 0, 0, fail(ErrInvalidRequest, "that screen is no longer connected")
	}
	d := displays[int(index)].Bounds
	return d.X + min(d.W-1, int(fx*float64(d.W))), d.Y + min(d.H-1, int(fy*float64(d.H))), nil
}
