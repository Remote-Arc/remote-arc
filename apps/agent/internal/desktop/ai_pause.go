package desktop

// The owner can pause the AI, from Live Desktop or at the computer. Pausing
// counts at once: any AI input stops at its next step, and every desktop call
// after it is refused, one that already waits for its turn included. Only the
// owner resumes the AI, which must look again first. A pause never ends on
// its own, and not with the Agent either (pause_mark.go).

// ControlStateType tells viewers whether the AI is paused.
const ControlStateType = "desktop_control_state"

const ErrAIPaused = "DESKTOP_AI_PAUSED"

// AIPaused reports whether the owner paused the AI. It never waits.
func (m *Manager) AIPaused() bool { return m.ctl.paused.Load() != 0 }

// PauseAI stops the AI's desktop input until the owner resumes it. It sets
// the mark and returns, without waiting for the action it stops.
func (m *Manager) PauseAI() {
	if m == nil {
		return
	}
	m.ctl.paused.Store(m.ctl.pauses.Add(1))
	m.PauseSaved()
	m.emitAIState("paused")
}

// ResumeAI lets the AI act again, once the action that the pause stopped has
// ended: it must not go on where it was. Its old snapshots are forgotten: the
// screen changed while it was paused, so it must look again. ResumeAI does not
// wait for any of this; the channel is closed when it is done. A pause that
// comes meanwhile stands, because this resumes only the one before it.
func (m *Manager) ResumeAI() <-chan struct{} {
	done := make(chan struct{})
	if m == nil {
		close(done)
		return done
	}
	pause := m.ctl.paused.Load()
	go func() {
		defer close(done)
		m.mu.Lock()
		defer m.mu.Unlock()
		if !m.ctl.paused.CompareAndSwap(pause, 0) {
			return
		}
		m.PauseSaved()
		m.snapshots = nil
		m.emitAIState("resumed")
	}()
	return done
}

// ControlState sends whether the AI is paused, for a viewer that just joined.
func (m *Manager) ControlState() { m.emitAIState("current") }

// emitAIState tells the viewers whether the AI is paused now. The lock keeps
// two of these in the order they were read, so the last one is always true.
func (m *Manager) emitAIState(reason string) {
	m.ctl.mu.Lock()
	defer m.ctl.mu.Unlock()
	m.emitControl(map[string]any{"type": ControlStateType, "ai_paused": m.AIPaused(), "reason": reason})
}

// aiTurn lets an AI's action begin: after the owner's input that is on its way
// to the computer, so that it never lands in the middle of a text they type,
// and only while the AI is not paused.
func (m *Manager) aiTurn() error {
	m.ctl.sending.Lock()
	defer m.ctl.sending.Unlock()
	return m.aiPausedErr()
}

// aiPausedErr refuses an AI desktop call while the owner has paused the AI.
func (m *Manager) aiPausedErr() error {
	if m.AIPaused() {
		return fail(ErrAIPaused, "the owner paused Remote Arc in Live Desktop. Wait until they resume it, then take a new desktop_snapshot. Do not try to work around the pause.")
	}
	return nil
}
