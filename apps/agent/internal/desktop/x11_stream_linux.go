//go:build linux

package desktop

import (
	"image"
	"sync"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktopvideo"
)

// Linux streams Live Desktop from the X11 display through shared memory
// (live_stream.go).

// StreamDisplay streams a display, in screen pixels, at its own resolution.
func (p *x11Platform) StreamDisplay(display Rect, maxWidth, fps int) (screenStream, error) {
	if !desktopvideo.ScreenStreamAvailable() {
		return nil, desktopvideo.ErrUnsupported
	}
	bounds := image.Rect(display.X, display.Y, display.X+display.W, display.Y+display.H)
	stream, err := desktopvideo.StartScreenStream(bounds, maxWidth, fps)
	if err != nil {
		return nil, err
	}
	return systemStream{stream}, nil
}

// StreamCheck reads whether the session is unlocked with no screen saver
// over it, and which windows are on it. A list that cannot be read is not
// usable. logind's locked flag takes a program to read, too slow for every
// frame, so the stream sees a lock up to about lockHintEvery late: the
// picture of the lock screen is what goes out meanwhile.
func (p *x11Platform) StreamCheck() streamCheck {
	check := streamCheck{from: desktopvideo.HostTime()}
	locked := p.saverOn() || p.lockHint.get(sessionLocked)
	windows, err := p.Windows()
	displays, displaysErr := p.Displays()
	check.to = desktopvideo.HostTime()
	if err != nil || displaysErr != nil || locked || check.from == 0 {
		return check
	}
	check.usable, check.windows, check.displays = true, windows, displayBounds(displays)
	return check
}

const (
	// lockHintEvery is how old the kept flag may be before it is read again
	// in the background.
	lockHintEvery = 500 * time.Millisecond
	// lockHintStale is how old it may be at all: one older, from before the
	// stream, is read again before it is used.
	lockHintStale = 2 * time.Second
)

// lockedHint keeps the last reading of a locked flag that is slow to read.
type lockedHint struct {
	mu      sync.Mutex
	locked  bool
	readAt  time.Time
	reading bool
	// every and stale are lockHintEvery and lockHintStale, shorter in tests.
	every, stale time.Duration
}

func (h *lockedHint) get(read func() bool) bool {
	h.mu.Lock()
	every, stale := h.every, h.stale
	if every == 0 {
		every, stale = lockHintEvery, lockHintStale
	}
	age := time.Since(h.readAt)
	if h.readAt.IsZero() || age >= stale {
		h.mu.Unlock()
		locked := read()
		h.mu.Lock()
		defer h.mu.Unlock()
		h.locked, h.readAt = locked, time.Now()
		return locked
	}
	defer h.mu.Unlock()
	if age >= every && !h.reading {
		h.reading = true
		go func() {
			locked := read()
			h.mu.Lock()
			h.locked, h.readAt, h.reading = locked, time.Now(), false
			h.mu.Unlock()
		}()
	}
	return h.locked
}
