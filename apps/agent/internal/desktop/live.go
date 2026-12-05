package desktop

// Live Desktop: the owner watches the desktop from the Dashboard or the
// phone while AI works on it. The Agent pushes masked, bounded JPEG frames and
// two pointers: Remote Arc's own pointer, where the AI last pointed, and the
// system pointer, which is the person's. Nothing is stored; frames go to the
// Relay and are dropped when the connection is slow. Input from the owner
// arrives separately (control.go).

import (
	"errors"
	"fmt"
	"hash/maphash"
	"math"
	"sync"
	"time"
)

const (
	// liveLease is how long one viewer heartbeat keeps capture running.
	liveLease = 30 * time.Second
	// liveTick is how often the pointers are read. Frames are slower.
	liveTick       = 200 * time.Millisecond
	liveFrameEvery = 500 * time.Millisecond
	// liveCursorKeepalive resends unchanged pointers so a viewer that joined
	// between frames still draws them.
	liveCursorKeepalive = 2 * time.Second
	liveMaxWidth        = 1280
	// liveMaxFrameBytes keeps one frame inside the Relay's per-message limit
	// (the same 200 KB bound as the Browser Runner live view).
	liveMaxFrameBytes = 200 * 1024
	liveJPEGQuality   = 60
	liveMinQuality    = 25
	// While the owner uses the computer from a viewer, frames come twice as
	// often at a lower quality, so their own input shows sooner.
	liveControlFrameEvery = 250 * time.Millisecond
	liveControlQuality    = 50
	// A viewer on a slow connection asks for "low": smaller, rarer frames.
	liveLowMaxWidth     = 960
	liveLowQuality      = 40
	liveLowFrameEvery   = 800 * time.Millisecond
	liveLowControlEvery = 400 * time.Millisecond
	// An unchanged screen sends no frame, but at least one this often.
	liveUnchangedKeepalive = 3 * time.Second
	// aiPointerShown keeps Remote Arc's pointer on the live view while the AI
	// is working, even while the person moves their own.
	aiPointerShown = 3 * time.Minute
)

// Live message types sent to the Relay.
const (
	LiveFrameType  = "desktop_frame"
	LiveCursorType = "desktop_cursor"
)

// Live states in a frame message.
const (
	LiveStateLive        = "live"
	LiveStateLocked      = "locked"
	LiveStateUnsupported = "unsupported"
	LiveStateError       = "error"
)

var liveHashSeed = maphash.MakeSeed()

// livePointer is where the AI last pointed: physical pixels and when.
type livePointer struct {
	known  bool
	x, y   int
	at     time.Time
	action string
	seq    int
	acting bool
}

type liveState struct {
	mu      sync.Mutex
	until   time.Time
	running bool
	out     chan map[string]any
	// display is the display of the last frame, for mapping pointers.
	display Rect
	ai      livePointer
	aiCall  time.Time // last desktop tool call of any kind
	// last pointer message, to send only changes.
	lastCursor string
	lastSent   time.Time
	// pinDisplay is the display the viewer chose, counted from 1; 0 follows the pointer.
	pinDisplay int
	// quality is the viewer's request: "low" on a slow connection, else normal.
	quality string
	// lastFrameHash and lastFrameAt let an unchanged screen skip frames.
	lastFrameHash uint64
	lastFrameAt   time.Time
	// patch numbers frames and sends changed regions (live_patches.go);
	// pace sets the frame rate (live_pace.go). Both need a pacing Relay.
	patch livePatchState
	pace  livePace
	// video is the H.264 publication, when the Relay started one (live_video.go).
	video liveVideo
}

// LiveMessages are the frame and pointer messages for the Relay.
func (m *Manager) LiveMessages() <-chan map[string]any { return m.liveOut() }

func (m *Manager) liveOut() chan map[string]any {
	m.live.mu.Lock()
	defer m.live.mu.Unlock()
	if m.live.out == nil {
		m.live.out = make(chan map[string]any, 2)
	}
	return m.live.out
}

func (m *Manager) runLive() {
	if m.p.Ready() != nil || m.p.Start() != nil {
		m.emitLive(liveStatus(LiveStateUnsupported))
		m.live.mu.Lock()
		m.live.running = false
		m.live.until = time.Time{}
		m.live.mu.Unlock()
		return
	}
	var lastFrame, lastCursor time.Time
	for m.liveContinue() {
		sent := false
		if time.Since(lastFrame) >= m.liveFrameEvery() {
			lastFrame = time.Now()
			frame := m.liveFrame()
			sent = frame != nil && m.emitLive(frame)
			m.liveNote(frame, time.Since(lastFrame), sent)
		}
		// A frame carries the pointers; otherwise they are read every liveTick.
		if !sent && time.Since(lastCursor) >= liveTick {
			lastCursor = time.Now()
			if cursor := m.liveCursorChange(); cursor != nil {
				m.emitLive(cursor)
			}
		}
		time.Sleep(m.liveStepEvery())
	}
	m.endVideo()
}

// emitLive queues a message for the Relay and reports whether there was room.
func (m *Manager) emitLive(msg map[string]any) bool {
	out := m.liveOut()
	select {
	case out <- msg:
		return true
	default:
		// A slow connection drops the message; the next one replaces it.
		return false
	}
}

func liveStatus(state string) map[string]any {
	return map[string]any{"type": LiveFrameType, "state": state}
}

// liveFrame captures the display under the pointer, masks protected windows
// before encoding, and returns the frame with both pointers, or nil when the
// screen has not changed since a recent frame.
func (m *Manager) liveFrame() map[string]any {
	if m.p.Locked() {
		// Never capture the lock screen or a secure system prompt.
		return liveStatus(LiveStateLocked)
	}
	reads := m.readFrame()
	displays := reads.displays
	if reads.displaysErr != nil || len(displays) == 0 {
		return liveStatus(LiveStateError)
	}
	if reads.windowsErr != nil {
		// Without the window list nothing can be masked: send no pixels.
		return liveStatus(LiveStateError)
	}
	// One pointer read per frame: it picks the display and places both pointers.
	cx, cy, cursorErr := reads.cx, reads.cy, reads.cursorErr
	index := m.liveDisplayIndex(displays, cx, cy, cursorErr)
	display := displays[index].Bounds
	pixels, masked, err := m.captureMasked(display, reads.windows)
	if errors.Is(err, errCaptureLocked) {
		return liveStatus(LiveStateLocked)
	}
	if err != nil {
		return liveStatus(LiveStateError)
	}
	width, height, quality := m.liveFrameSize(display)
	if m.unchanged(pixels, display) {
		m.liveVideoStill()
		return nil
	}
	scaled := scaleLive(pixels, width, height)
	video := m.liveVideoFrame(scaled, false)
	var msg map[string]any
	if video && m.liveVideoOnly() {
		// Every viewer plays the video: only the frame's details go to the Relay.
		m.live.mu.Lock()
		m.live.display = display
		m.live.mu.Unlock()
		if msg = m.liveVideoDetails(width, height, index, len(displays), masked); msg == nil {
			return nil
		}
		width, height = width&^1, height&^1
	} else {
		var ok bool
		if msg, ok = m.livePicture(scaled, display, quality); !ok {
			return liveStatus(LiveStateError)
		}
		if msg == nil {
			return nil // no change visible at the frame's size
		}
		m.live.mu.Lock()
		m.live.display = display
		m.live.mu.Unlock()
	}
	msg["type"], msg["state"] = LiveFrameType, LiveStateLive
	msg["width"], msg["height"] = width, height
	msg["display"] = map[string]any{"index": index, "count": len(displays)}
	if masked > 0 {
		msg["masked_windows"] = masked
	}
	cursor := m.liveCursorAt(cx, cy, cursorErr)
	msg["cursor"] = cursor
	m.live.mu.Lock()
	m.live.lastCursor = cursorKey(cursor)
	m.live.lastSent = m.now()
	m.live.mu.Unlock()
	return msg
}

// liveDisplayIndex is the display the viewer chose, or else the one under the
// pointer, which also follows the AI's input.
func (m *Manager) liveDisplayIndex(displays []Display, x, y int, cursorErr error) int {
	m.live.mu.Lock()
	pinned := m.live.pinDisplay - 1
	m.live.mu.Unlock()
	if pinned >= 0 && pinned < len(displays) {
		return pinned
	}
	if cursorErr == nil {
		for i, d := range displays {
			if d.Bounds.contains(x, y) {
				return i
			}
		}
	}
	for i, d := range displays {
		if d.Primary {
			return i
		}
	}
	return 0
}

// liveCursorChange returns a pointer message when something moved, or
// periodically so late viewers still see the pointers.
func (m *Manager) liveCursorChange() map[string]any {
	m.live.mu.Lock()
	ready := !m.live.display.empty()
	m.live.mu.Unlock()
	if !ready {
		return nil
	}
	cursor := m.liveCursor()
	key := cursorKey(cursor)
	now := m.now()
	m.live.mu.Lock()
	defer m.live.mu.Unlock()
	if key == m.live.lastCursor && now.Sub(m.live.lastSent) < liveCursorKeepalive {
		return nil
	}
	if key != m.live.lastCursor {
		m.live.pace.movedAt = now
	}
	m.live.lastCursor = key
	m.live.lastSent = now
	return map[string]any{"type": LiveCursorType, "cursor": cursor}
}

// AIActive reports whether Remote Arc's AI is acting on the desktop or did
// within the last moments, for the indicator on the computer itself.
func (m *Manager) AIActive() bool {
	if m == nil {
		return false
	}
	now := m.now()
	m.live.mu.Lock()
	defer m.live.mu.Unlock()
	return m.live.ai.acting || now.Sub(m.live.aiCall) < indicatorLinger
}

// liveCursorAt works out both pointers. Remote Arc's pointer is where the AI
// last pointed and stays shown while the AI is working (aiPointerShown); the
// system pointer is the person's, whether they move it at the computer or
// from a viewer. While an AI click has borrowed the system pointer, only
// Remote Arc's is drawn there. Positions are fractions (0 to 1) of the
// frame's display; x, y and cursorErr are one read of the system pointer.
func (m *Manager) liveCursorAt(x, y int, cursorErr error) map[string]any {
	userAt := m.p.LastUserInput()
	now := m.now()
	m.live.mu.Lock()
	display, ai, aiCall := m.live.display, m.live.ai, m.live.aiCall
	m.live.mu.Unlock()
	out := map[string]any{
		"user_active": !userAt.IsZero() && now.Sub(userAt) < userQuiet,
		"ai_active":   ai.acting || now.Sub(aiCall) < indicatorLinger,
		"ai_paused":   m.AIPaused(),
	}
	if ai.known && (ai.acting || now.Sub(aiCall) < aiPointerShown) {
		if p := fraction(display, ai.x, ai.y); p != nil {
			p["action"] = ai.action
			p["seq"] = ai.seq
			p["acting"] = ai.acting
			out["ai"] = p
		}
	}
	borrowed := ai.acting && cursorErr == nil && x == ai.x && y == ai.y
	if cursorErr == nil && !borrowed {
		if p := fraction(display, x, y); p != nil {
			out["user"] = p
		}
	}
	return out
}

// liveCursor reads the system pointer once and works out both pointers.
func (m *Manager) liveCursor() map[string]any {
	x, y, err := m.p.Cursor()
	return m.liveCursorAt(x, y, err)
}

func fraction(display Rect, x, y int) map[string]any {
	if display.empty() || !display.contains(x, y) {
		return nil
	}
	round := func(v float64) float64 { return math.Round(v*10000) / 10000 }
	return map[string]any{
		"x": round((float64(x-display.X) + 0.5) / float64(display.W)),
		"y": round((float64(y-display.Y) + 0.5) / float64(display.H)),
	}
}

// cursorKey compares pointer messages; fmt prints map keys in sorted order.
func cursorKey(cursor map[string]any) string { return fmt.Sprint(cursor) }

// noteAICall records any desktop tool call, which keeps the AI pointer shown.
func (m *Manager) noteAICall() {
	m.live.mu.Lock()
	m.live.aiCall = m.now()
	m.live.mu.Unlock()
}

// noteAIPointer records that the AI is about to send pointer input ending at
// the physical point x,y.
func (m *Manager) noteAIPointer(action string, x, y int) {
	m.live.mu.Lock()
	defer m.live.mu.Unlock()
	m.live.ai = livePointer{known: true, x: x, y: y, at: m.now(), action: action, seq: m.live.ai.seq + 1, acting: true}
	m.live.aiCall = m.now()
}

// noteAIKeys records keyboard input, which does not move the pointer.
func (m *Manager) noteAIKeys(action string) {
	m.live.mu.Lock()
	defer m.live.mu.Unlock()
	m.live.ai.action = action
	m.live.ai.seq++
	m.live.ai.acting = true
	m.live.aiCall = m.now()
}

// noteAIDone marks the end of an input. A completed pointer input counts as
// the AI's from when it finished, so the person's earlier movements stay
// older. An input the person interrupted leaves the pointer theirs.
func (m *Manager) noteAIDone(pointer, completed bool) {
	m.live.mu.Lock()
	defer m.live.mu.Unlock()
	m.live.ai.acting = false
	if pointer && completed && m.live.ai.known {
		m.live.ai.at = m.now()
	}
	m.live.aiCall = m.now()
}
