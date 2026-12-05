package desktop

import "time"

// Adaptive frame rate, only with a Relay that paces numbered frames: an
// older Relay drops frames that come faster than its fixed pace, so without
// one the fixed intervals stay. While the picture changes, or someone is
// using the computer, frames come as fast as the computer can capture and
// encode them in two thirds of its time and the connection can carry them;
// a computer left alone is looked at once a second.

const (
	// liveStep is how often the loop wakes with a pacing Relay.
	liveStep = 50 * time.Millisecond
	// The fastest frames while the picture changes, per mode.
	liveFastEvery           = 200 * time.Millisecond
	liveFastControlEvery    = 120 * time.Millisecond
	liveFastLowEvery        = 400 * time.Millisecond
	liveFastLowControlEvery = 250 * time.Millisecond
	// liveChangeWindow keeps the fast pace this long after the last change,
	// pointer move or AI action.
	liveChangeWindow = 2 * time.Second
	// After liveIdleAfter with none of those, the screen is read every liveIdleEvery.
	liveIdleAfter = 10 * time.Second
	liveIdleEvery = time.Second
	// Base64 bytes a second the frames may use, normal and with data saver.
	liveFrameBudget    = 400_000
	liveLowFrameBudget = 140_000
	// A full send queue doubles the interval, up to liveMaxSlow times.
	liveMaxSlow  = 8.0
	liveMaxEvery = 4 * time.Second
)

// livePace is what the last frames cost and when the picture last changed.
type livePace struct {
	changedAt time.Time // last frame sent with pixels
	movedAt   time.Time // last pointer change
	busy      time.Duration
	bytes     int
	slow      float64
}

// liveFrameEvery is how long to wait between frames.
func (m *Manager) liveFrameEvery() time.Duration {
	m.live.mu.Lock()
	low := m.live.quality == "low"
	paced := m.live.patch.paced
	pace, aiCall, acting := m.live.pace, m.live.aiCall, m.live.ai.acting
	m.live.mu.Unlock()
	video := m.liveVideoOnly()
	controlled := m.remoteActive()
	every, fast, budget := liveFrameEvery, liveFastEvery, liveFrameBudget
	switch {
	case low && controlled:
		every, fast, budget = liveLowControlEvery, liveFastLowControlEvery, liveLowFrameBudget
	case low:
		every, fast, budget = liveLowFrameEvery, liveFastLowEvery, liveLowFrameBudget
	case controlled:
		every, fast = liveControlFrameEvery, liveFastControlEvery
	}
	if !paced {
		return every
	}
	if video {
		// The picture goes to the SFU, not through the Relay socket.
		fast = liveVideoFastEvery
		if low {
			fast = liveVideoFastLowEvery
		}
	}
	now := m.now()
	within := func(d time.Duration) bool {
		for _, t := range []time.Time{pace.changedAt, pace.movedAt, aiCall} {
			if !t.IsZero() && now.Sub(t) < d {
				return true
			}
		}
		return false
	}
	switch {
	case controlled || acting || within(liveChangeWindow):
		every = max(fast, pace.busy*3/2, time.Duration(pace.bytes)*time.Second/time.Duration(budget))
	case !within(liveIdleAfter):
		every = max(every, liveIdleEvery)
	}
	return min(time.Duration(float64(every)*max(1, pace.slow)), liveMaxEvery)
}

// liveStepEvery is how often the loop wakes: often enough for the fastest frames.
func (m *Manager) liveStepEvery() time.Duration {
	m.live.mu.Lock()
	defer m.live.mu.Unlock()
	switch {
	case m.live.patch.paced && m.liveVideoOnlyLocked():
		return liveVideoStep
	case m.live.patch.paced:
		return liveStep
	}
	return liveTick
}

// liveNote records what a frame cost and whether it was sent. A frame the
// send queue had no room for, or a screen that stopped being live, means the
// viewers no longer have the last frame: the next one is whole.
func (m *Manager) liveNote(frame map[string]any, busy time.Duration, sent bool) {
	m.live.mu.Lock()
	defer m.live.mu.Unlock()
	p := &m.live.pace
	p.busy = busy
	switch {
	case frame == nil:
	case frame["state"] != LiveStateLive:
		m.live.patch.wantKey = true
	case !sent:
		m.live.patch.wantKey = true
		p.slow = min(max(p.slow, 1)*2, liveMaxSlow)
	default:
		p.slow = max(1, p.slow*0.8)
		p.changedAt = m.now()
		p.bytes = frameBytes(frame)
	}
}

// frameBytes is the size of a frame's pictures as sent.
func frameBytes(frame map[string]any) int {
	if data, ok := frame["data"].(string); ok {
		return len(data)
	}
	total := 0
	patches, _ := frame["patches"].([]map[string]any)
	for _, patch := range patches {
		data, _ := patch["data"].(string)
		total += len(data)
	}
	return total
}
