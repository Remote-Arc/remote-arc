package desktop

import "time"

// The viewer's lease and choices, as the Relay sends them (docs/live-computer.md).

// LiveHeartbeat starts or extends watching (watching=true) or stops it. It is
// an authenticated Dashboard control sent by the Relay, never an AI tool, and
// the Relay only sends it for a computer whose owner turned on desktop control.
func (m *Manager) LiveHeartbeat(watching bool) { m.liveWatch(watching, nil, false) }

// LiveWatch is a heartbeat from a Relay that paces numbered frames: patches
// says whether every viewer draws changed regions, and key asks for a whole
// frame next, for a viewer that just joined or lost its place.
func (m *Manager) LiveWatch(patches, key bool) { m.liveWatch(true, &patches, key) }

// StopLive ends watching at once, for example when the Relay connection drops.
func (m *Manager) StopLive() { m.LiveHeartbeat(false) }

// liveReturn is how long somebody who stopped watching is still expected back:
// a page that loads again or a connection that dropped is not the end of it.
const liveReturn = time.Minute

// LiveWatched reports whether somebody watches this screen from elsewhere, or
// did within the last minute. The heartbeats come more often than that.
func (m *Manager) LiveWatched() bool {
	if m == nil {
		return false
	}
	ago := m.now().UnixMilli() - m.live.watched.Load()
	return ago >= 0 && ago < liveReturn.Milliseconds() // less than 0: the clock was set back
}

// liveWatch sets the lease and the Relay's frame choices under one lock, so a
// loop that ends because the lease ran out cannot clear choices sent with
// the heartbeat that renews it.
func (m *Manager) liveWatch(watching bool, patches *bool, key bool) {
	if m == nil {
		return
	}
	m.liveOut() // make sure the channel exists before the loop runs
	m.live.mu.Lock()
	if watching || !m.live.until.IsZero() {
		m.live.watched.Store(m.now().UnixMilli())
	}
	if !watching {
		m.live.until = time.Time{}
		m.live.mu.Unlock()
		return
	}
	if patches != nil {
		m.live.patch.paced = true
		m.live.patch.allowed = *patches
	}
	if key {
		m.live.patch.wantKey = true
	}
	m.live.until = m.now().Add(liveLease)
	start := !m.live.running
	m.live.running = true
	m.live.lastCursor = ""
	m.live.mu.Unlock()
	if start {
		go m.runLive()
	}
}

// LiveOptions applies the viewer's choices: display counted from 0, or -1 to
// follow the pointer; quality "low" for a slow connection, else normal.
func (m *Manager) LiveOptions(display int, quality string) {
	if m == nil {
		return
	}
	m.live.mu.Lock()
	defer m.live.mu.Unlock()
	m.live.pinDisplay = max(0, display+1)
	if quality != "low" {
		quality = ""
	}
	m.live.quality = quality
	// The next tick sends a frame with the new choices.
	m.live.lastFrameHash = 0
}

// liveContinue reports whether a viewer still holds the lease. When none does
// it ends the loop in the same step, so a heartbeat that arrives meanwhile
// starts a new one instead of being lost.
func (m *Manager) liveContinue() bool {
	m.live.mu.Lock()
	if m.now().Before(m.live.until) {
		m.live.mu.Unlock()
		return true
	}
	m.live.running = false
	m.live.display = Rect{}
	m.live.pinDisplay = 0
	m.live.quality = ""
	m.live.patch = livePatchState{}
	m.live.pace = livePace{}
	m.live.mu.Unlock()
	return false
}
