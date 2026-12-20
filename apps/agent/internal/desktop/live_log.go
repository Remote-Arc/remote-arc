package desktop

import (
	"fmt"
	"time"
)

// What this computer's log says about a Live Desktop session, so a view
// that shows no picture can be told apart from one whose pictures never
// left the Agent: one line when the first picture goes out, or one line when
// none has after liveQuietAfter. Nothing per frame, and nothing of the
// picture itself.

// liveQuietAfter is how long a session may go without a picture before the
// log says so.
const liveQuietAfter = 10 * time.Second

// UseLog gives Live Desktop this computer's log (the Agent's).
func (m *Manager) UseLog(log func(level, message string)) {
	m.live.mu.Lock()
	m.live.log = log
	m.live.mu.Unlock()
}

// liveFirst is one session's note; done once it was written. The live loop
// owns it, so checking it costs one bool a frame.
type liveFirst struct {
	start time.Time
	done  bool
	last  string // the last state sent, for the quiet line
}

// note writes the session's one line when a picture went out, or when none
// has after liveQuietAfter.
func (m *Manager) note(f *liveFirst, frame map[string]any, sent bool, now time.Time) {
	if frame != nil && sent {
		state, _ := frame["state"].(string)
		f.last = state
		if lock, _ := frame["lock"].(string); lock != "" {
			f.last += ", " + lock
		}
		if state == LiveStateLive {
			f.done = true
			m.writeLog("info", fmt.Sprintf("Live Desktop: first picture sent after %s (%vx%v, %s, %s)",
				now.Sub(f.start).Round(time.Millisecond), frame["width"], frame["height"], pictureKind(frame), lockName(frame)))
			return
		}
	}
	if now.Sub(f.start) < liveQuietAfter {
		return
	}
	f.done = true
	last := f.last
	if last == "" {
		last = "nothing sent"
	}
	m.writeLog("warn", fmt.Sprintf("Live Desktop: no picture sent in %s (last: %s)", liveQuietAfter, last))
}

func (m *Manager) writeLog(level, message string) {
	m.live.mu.Lock()
	log := m.live.log
	m.live.mu.Unlock()
	if log != nil {
		log(level, message)
	}
}

// pictureKind is how a frame carries its picture, with its size as sent.
func pictureKind(frame map[string]any) string {
	if frame["video"] == true {
		return "in the video"
	}
	if _, ok := frame["patches"]; ok {
		return fmt.Sprintf("changed regions, %d bytes", frameBytes(frame))
	}
	return fmt.Sprintf("whole picture, %d bytes", frameBytes(frame))
}

func lockName(frame map[string]any) string {
	if lock, _ := frame["lock"].(string); lock != "" {
		return "lock " + lock
	}
	return "unlocked"
}
