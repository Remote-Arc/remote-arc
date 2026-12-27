package codingagent

import "time"

// What a session prints goes to the Relay in pieces. The person waits for the first
// words after a pause, so those go at once; while it goes on printing, one piece in
// pushEvery is enough, and costs the Relay no more than that.
const (
	pushEvery = 150 * time.Millisecond
	// Lines that are printed together go together.
	pushFirst = 10 * time.Millisecond
)

// untilPushLocked is how long a line that was just printed waits for its push.
func (m *Manager) untilPushLocked(s *session) time.Duration {
	return max(pushFirst, m.pace-time.Since(s.pushedAt))
}
