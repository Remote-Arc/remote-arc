package desktop

// How large, how often and with how many bits a second a stream sends the
// screen (live_stream.go). The Relay says the most it may be with each watch,
// from the owner's plan, so those limits can change without a new Agent; the
// Agent keeps them within its own.

const (
	// The most a stream may be, whatever the Relay asks for, and what it is
	// when the Relay asks for nothing.
	liveStreamFPS      = 60
	liveStreamMaxWidth = 2560
	// The least the Relay's limits can make it.
	liveStreamMinFPS   = 5
	liveStreamMinWidth = 640
	// Data saver.
	liveStreamLowFPS     = 30
	liveStreamLowWidth   = 1280
	liveStreamLowBitrate = 1_200_000
)

// streamSize is the most a stream may be: its width in pixels, its frames a
// second, and whether data saver holds its bit rate.
type streamSize struct {
	maxWidth, fps int
	low           bool
}

// liveStreamSize is the lower of what the Relay allows (LiveStreamLimits)
// and, with data saver on, its own size.
func liveStreamSize(maxWidth, fps int, low bool) streamSize {
	size := streamSize{liveStreamMaxWidth, liveStreamFPS, low}
	if maxWidth > 0 {
		size.maxWidth = min(max(maxWidth, liveStreamMinWidth), liveStreamMaxWidth)
	}
	if fps > 0 {
		size.fps = min(max(fps, liveStreamMinFPS), liveStreamFPS)
	}
	if low {
		size.maxWidth, size.fps = min(size.maxWidth, liveStreamLowWidth), min(size.fps, liveStreamLowFPS)
	}
	return size
}

// LiveStreamLimits is the most the Relay lets a stream be: maxWidth pixels
// wide and fps frames a second. Zero, from a Relay that says nothing, leaves
// that at the most the Agent streams. A running stream starts again at the
// new size.
func (m *Manager) LiveStreamLimits(maxWidth, fps int) {
	if m == nil {
		return
	}
	m.live.mu.Lock()
	m.live.stream.maxWidth, m.live.stream.fps = maxWidth, fps
	m.live.mu.Unlock()
}

// liveStreamBitrate is about 0.05 bits a pixel for each frame, which keeps
// text sharp. At 60 frames a second it is at least 2 Mbit/s and at 30 at
// least 1, and never more than a 16:10 picture as wide as the stream may be
// needs, nor 12 Mbit/s: a display on its side is not worth more. Data saver
// keeps to 1.2 Mbit/s.
func liveStreamBitrate(width, height int, size streamSize) int {
	if size.low {
		return liveStreamLowBitrate
	}
	least := 2_000_000 * size.fps / liveStreamFPS
	most := min(size.maxWidth*(size.maxWidth*10/16)*size.fps/20, 12_000_000)
	return min(max(width*height*size.fps/20, least), most)
}
