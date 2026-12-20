package desktop

import (
	"image"
	"slices"
	"sync"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktopvideo"
)

// Streamed Live Desktop video. Where the platform can stream a display
// (macOS ScreenCaptureKit, Windows Desktop Duplication, an X11 display read
// through shared memory on Linux) and every viewer plays the video, frames no
// longer come from a screenshot each: the system sends one whenever the
// picture changes, up to liveStreamFPS a second, at the display's own
// resolution, and it is encoded where it lies. Each frame is checked and
// masked before it is encoded. The stream checks the screen in-process after
// each frame arrives, and keeps its recent checks: the one made at least
// liveStreamCompose before the frame is shown, every one since and the one
// after must all find this user's own unlocked desktop, and every protected
// window any of them lists is painted over in the frame's own memory. A
// frame with no check that old is dropped. The live loop still sends the frame's details and the
// pointers, and stops the stream when the screen locks, the display, the
// viewers or the publication change, or Live Desktop ends.

const (
	liveStreamFPS      = 60
	liveStreamLowFPS   = 30
	liveStreamMaxWidth = 2560
	liveStreamLowWidth = 1280
	// liveStreamWait is how long the stream waits for a frame before it
	// answers a key frame request or keeps a still screen's video going.
	liveStreamWait = 50 * time.Millisecond
	// liveStreamRefineWait is the wait while the encoder still sharpens a
	// still picture (desktopvideo.Refiner): the same frame again sooner.
	liveStreamRefineWait = 33 * time.Millisecond
	// liveStreamChecks is how many checks are kept to find one from before
	// a frame was on the screen.
	liveStreamChecks = 16
	// After a stream ends by itself the live loop waits liveStreamRetry
	// before another; after one fails, liveStreamBroken.
	liveStreamRetry  = 2 * time.Second
	liveStreamBroken = 5 * time.Minute
	// liveStreamCursorEvery is how often the pointers may be sent while
	// streaming; the Relay passes one update every 90 ms.
	liveStreamCursorEvery = 100 * time.Millisecond
	liveStreamLowBitrate  = 1_200_000
	// liveStreamCompose is longer than any frame takes from being composed
	// to being shown (a frame's time is the refresh it is composed for, up
	// to a few refreshes later), so a check this long before that time is
	// from before the frame's picture.
	liveStreamCompose = 100 * time.Millisecond
)

// screenStreamer is a platform that can stream a display as frames that
// stay in the system's memory.
type screenStreamer interface {
	// StreamDisplay streams the display with these bounds at its own
	// resolution, at most maxWidth pixels wide, up to fps frames a second.
	StreamDisplay(display Rect, maxWidth, fps int) (screenStream, error)
	// StreamCheck looks at the screen in-process, on the clock frames are
	// stamped with.
	StreamCheck() streamCheck
}

type screenStream interface {
	Size() (width, height int)
	// Next is the newest frame not taken yet, waiting up to wait, or nil.
	Next(wait time.Duration) streamFrame
	// Ended reports whether no frame can come any more: the capture failed
	// or the system stopped it.
	Ended() bool
	Stop()
}

type streamFrame interface {
	desktopvideo.Surface
	// At is when the frame is shown on the screen, in nanoseconds on
	// StreamCheck's clock.
	At() uint64
}

// streamCheck is one look at the screen. Everything in it was read after
// from and before to, in nanoseconds.
type streamCheck struct {
	from, to uint64
	// usable: this user's own desktop was on the screen, unlocked.
	usable  bool
	windows []Window
	// displays are where the displays were, read in the same look.
	displays []Rect
}

// shows reports whether the check was usable and saw display where the
// stream began. Protected windows are masked by where they are on that
// display, so once it moves, changes size or goes away the mask would miss
// them: the stream ends, and the live loop starts another where it is now.
func (c streamCheck) shows(display Rect) bool {
	return c.usable && slices.Contains(c.displays, display)
}

// displayBounds is where each display is, for a streamCheck.
func displayBounds(displays []Display) []Rect {
	bounds := make([]Rect, 0, len(displays))
	for _, d := range displays {
		bounds = append(bounds, d.Bounds)
	}
	return bounds
}

// streamKey is what a stream is for; any change starts another.
type streamKey struct {
	display Rect
	sink    videoSink
	low     bool
}

// streamRun is one running stream, owned by the live loop.
type streamRun struct {
	key  streamKey
	stop chan struct{}
	done chan struct{}

	width, height int
	mu            sync.Mutex
	masked        []map[string]any
	// retry is set when the stream ended by itself: how long the live loop
	// waits before starting another.
	retry time.Duration
}

func (r *streamRun) end(retry time.Duration) {
	r.mu.Lock()
	r.retry = retry
	r.mu.Unlock()
}

func (r *streamRun) state() (masked []map[string]any, retry time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.masked, r.retry
}

// liveStream is guarded by liveState.mu.
type liveStream struct {
	run     *streamRun
	retryAt time.Time
}

// liveStreamWanted reports whether the next frame may come from a stream:
// the platform streams, every viewer plays the video, and no stream failed
// lately.
func (m *Manager) liveStreamWanted() bool {
	if _, ok := m.p.(screenStreamer); !ok {
		return false
	}
	m.live.mu.Lock()
	defer m.live.mu.Unlock()
	return m.liveVideoOnlyLocked() && (m.live.stream.run != nil || !m.now().Before(m.live.stream.retryAt))
}

// streamDetails is what a frame message says about a streamed frame.
type streamDetails struct {
	width, height int
	masked        []map[string]any
}

// liveStreamFrame keeps a stream of display running and returns its frame
// details message (nil when the details did not change), or false when this
// frame needs a capture instead.
func (m *Manager) liveStreamFrame(display Rect, index, count int) (map[string]any, streamDetails, bool) {
	st, ok := m.p.(screenStreamer)
	if !ok {
		return nil, streamDetails{}, false
	}
	m.live.mu.Lock()
	want := streamKey{display, m.live.video.sink, m.live.quality == "low"}
	only, run := m.liveVideoOnlyLocked(), m.live.stream.run
	m.live.mu.Unlock()
	if run != nil {
		if _, retry := run.state(); retry > 0 || !only || run.key != want {
			m.stopStream()
			run = nil
		}
	}
	if !only {
		return nil, streamDetails{}, false
	}
	if run == nil {
		m.live.mu.Lock()
		wait := m.now().Before(m.live.stream.retryAt)
		m.live.mu.Unlock()
		if wait {
			return nil, streamDetails{}, false
		}
		if run = m.startStream(st, want); run == nil {
			return nil, streamDetails{}, false
		}
	}
	masked, _ := run.state()
	m.live.mu.Lock()
	m.live.display = display
	m.live.mu.Unlock()
	details := streamDetails{run.width, run.height, masked}
	return m.liveVideoDetails(run.width, run.height, index, count, masked), details, true
}

// startStream starts streaming and encoding for key, or returns nil and
// holds off the next try.
func (m *Manager) startStream(st screenStreamer, key streamKey) *streamRun {
	fps, maxWidth := liveStreamFPS, liveStreamMaxWidth
	if key.low {
		fps, maxWidth = liveStreamLowFPS, liveStreamLowWidth
	}
	// Every frame of the stream is composed after this check, even the
	// first, which ScreenCaptureKit sends however still the screen is.
	first := st.StreamCheck()
	if !first.shows(key.display) {
		m.streamRetry(liveStreamRetry)
		return nil
	}
	time.Sleep(liveStreamCompose)
	stream, err := st.StreamDisplay(key.display, maxWidth, fps)
	if err != nil {
		m.streamRetry(liveStreamBroken)
		return nil
	}
	width, height := stream.Size()
	cfg := desktopvideo.Config{Width: width, Height: height, FPS: fps, Bitrate: liveStreamBitrate(width, height, fps, key.low)}
	m.live.mu.Lock()
	newEncoder := m.live.video.newEncoder
	m.live.mu.Unlock()
	if newEncoder == nil {
		newEncoder = desktopvideo.New
	}
	enc, err := newEncoder(cfg)
	surfaces, ok := enc.(desktopvideo.SurfaceEncoder)
	if err != nil || !ok {
		if err == nil {
			enc.Close()
		}
		stream.Stop()
		m.streamRetry(liveStreamBroken)
		return nil
	}
	run := &streamRun{key: key, stop: make(chan struct{}), done: make(chan struct{}), width: width, height: height}
	m.live.mu.Lock()
	m.live.stream.run = run
	m.live.mu.Unlock()
	go m.runStream(run, st, stream, surfaces, first)
	return run
}

// liveStreamBitrate is about 0.05 bits a pixel for each frame, which keeps
// text sharp, between 2 and 12 Mbit/s; data saver keeps to 1.2 Mbit/s.
func liveStreamBitrate(width, height, fps int, low bool) int {
	if low {
		return liveStreamLowBitrate
	}
	return min(max(width*height*fps/20, 2_000_000), 12_000_000)
}

func (m *Manager) streamRetry(wait time.Duration) {
	m.live.mu.Lock()
	m.live.stream.retryAt = m.now().Add(wait)
	m.live.mu.Unlock()
}

// stopStream ends the running stream and waits for it. The live loop's own
// encoder starts afresh after, so the viewers' next frame is a key frame.
func (m *Manager) stopStream() {
	m.live.mu.Lock()
	run := m.live.stream.run
	m.live.stream.run = nil
	if run != nil {
		m.live.video.encFor, m.live.video.last = nil, nil
	}
	m.live.mu.Unlock()
	if run == nil {
		return
	}
	close(run.stop)
	<-run.done
	if _, retry := run.state(); retry > 0 {
		m.streamRetry(retry)
	}
}

// runStream checks, masks, encodes and sends each frame until it is stopped
// or something fails.
func (m *Manager) runStream(run *streamRun, st screenStreamer, stream screenStream, enc desktopvideo.SurfaceEncoder, first streamCheck) {
	defer close(run.done)
	defer stream.Stop()
	defer enc.Close()
	sink := run.key.sink
	checks := []streamCheck{first}
	var last streamFrame
	defer func() {
		if last != nil {
			last.Release()
		}
	}()
	var wroteAt time.Time
	for {
		select {
		case <-run.stop:
			return
		default:
		}
		refining := last != nil && refines(enc)
		wait := liveStreamWait
		if refining {
			wait = liveStreamRefineWait
		}
		frame := stream.Next(wait)
		if frame == nil {
			if stream.Ended() {
				// The capture stopped: sending the last frame again would
				// show a still picture of a screen that goes on changing.
				// The live loop captures instead and tries a stream again.
				run.end(liveStreamRetry)
				return
			}
			// A still screen: the last frame again when a viewer asks for a
			// key frame, while the encoder still sharpens it, and now and
			// then so a viewer can tell it from a stalled video.
			if last == nil {
				continue
			}
			key := sink.TakeKey()
			if !key && !refining && m.now().Sub(wroteAt) < liveVideoStillEvery {
				continue
			}
			if !st.StreamCheck().shows(run.key.display) {
				run.end(liveStreamRetry)
				return
			}
			if !m.writeStream(run, enc, last, key, time.Time{}) {
				return
			}
			wroteAt = m.now()
			continue
		}
		// This check comes after the frame arrived, so after its picture.
		check := st.StreamCheck()
		shownAt := streamShownAt(frame.At(), check.to, time.Now())
		checks = append(checks, check)
		if len(checks) > liveStreamChecks {
			checks = checks[1:]
		}
		if !check.shows(run.key.display) {
			frame.Release()
			run.end(liveStreamRetry)
			return
		}
		lists, ok := streamWindows(checks, frame.At())
		if !ok {
			frame.Release() // no check from before its picture
			continue
		}
		width, height := frame.Size()
		rects, masked := streamMask(forOwner, run.key.display, width, height, lists...)
		live := maskedLive(run.key.display, masked)
		if frame.Paint(rects) != nil {
			frame.Release()
			run.end(liveStreamBroken)
			return
		}
		if !m.writeStream(run, enc, frame, last == nil || sink.TakeKey(), shownAt) {
			frame.Release()
			return
		}
		run.mu.Lock()
		run.masked = live
		run.mu.Unlock()
		if last != nil {
			last.Release()
		}
		last, wroteAt = frame, m.now()
	}
}

// refines reports whether enc would sharpen a still picture if given the
// same frame again.
func refines(enc desktopvideo.Encoder) bool {
	r, ok := enc.(desktopvideo.Refiner)
	return ok && r.Refining()
}

// streamWindows is the window lists of the newest check made at least
// liveStreamCompose before a frame shown at at, and of every check since,
// or false when no check is that old or one of them was not usable.
func streamWindows(checks []streamCheck, at uint64) ([][]Window, bool) {
	compose := uint64(liveStreamCompose)
	for i := len(checks) - 1; i >= 0; i-- {
		if checks[i].to > at || at-checks[i].to < compose {
			continue
		}
		lists := [][]Window{}
		for _, c := range checks[i:] {
			if !c.usable {
				return nil, false
			}
			lists = append(lists, c.windows)
		}
		return lists, true
	}
	return nil, false
}

// streamShownAt is when a frame shown at at, on the clock of a check that
// ended at checked (wall-clock now), was on the screen: the frame's RTP
// timestamp. A frame stamped when it is sent would carry the time it took
// to check, mask and encode, which varies, and smooth motion would play
// unevenly. A frame not shown yet counts as shown now.
func streamShownAt(at, checked uint64, now time.Time) time.Time {
	if at == 0 || at >= checked {
		return now
	}
	return now.Add(-time.Duration(checked - at))
}

// writeStream encodes a frame and sends it, stamped with shownAt, when its
// picture was on the screen; zero for the last picture sent again, which is
// stamped when it is sent. Anything that goes wrong ends the publication,
// as for a captured frame, and the viewers go back to JPEG.
func (m *Manager) writeStream(run *streamRun, enc desktopvideo.SurfaceEncoder, frame streamFrame, key bool, shownAt time.Time) bool {
	out, err := enc.EncodeSurface(frame, key)
	if err != nil {
		run.key.sink.Stop()
		run.end(liveStreamBroken)
		return false
	}
	out.At = shownAt
	if run.key.sink.Write(out) != nil {
		// The publication ended; the next one may stream again.
		run.key.sink.Stop()
		run.end(liveStreamRetry)
		return false
	}
	if !shownAt.IsZero() {
		m.live.mu.Lock()
		m.live.pace.changedAt = m.now()
		m.live.mu.Unlock()
	}
	return true
}

// streamMask is where every window masked for who (protected.go) in the
// lists covers a width by height frame of display, rounded outwards, and
// those windows, once each, as captureMaskedAs lists them. Live Desktop
// streams for the owner, for whom nothing is masked.
func streamMask(who audience, display Rect, width, height int, lists ...[]Window) ([]image.Rectangle, []maskedWindow) {
	rects := []image.Rectangle{}
	masked := []maskedWindow{}
	handles := map[uintptr]bool{}
	for _, list := range lists {
		for _, w := range list {
			if !masks(w.App, who) || w.Minimized {
				continue
			}
			r := w.Bounds.intersect(display)
			if r.empty() || display.W <= 0 || display.H <= 0 {
				continue
			}
			x0, y0 := r.X-display.X, r.Y-display.Y
			x1, y1 := x0+r.W, y0+r.H
			rects = append(rects, image.Rect(
				x0*width/display.W, y0*height/display.H,
				(x1*width+display.W-1)/display.W, (y1*height+display.H-1)/display.H,
			))
			if !handles[w.Handle] {
				handles[w.Handle] = true
				masked = append(masked, maskedWindow{kind: blockedApps[w.App], app: w.App, bounds: r, handle: w.Handle})
			}
		}
	}
	return rects, masked
}

// liveCursorEvery is how often the live loop reads the pointers between
// frames: more often while a stream sends the picture.
func (m *Manager) liveCursorEvery() time.Duration {
	m.live.mu.Lock()
	defer m.live.mu.Unlock()
	if m.live.stream.run != nil {
		return liveStreamCursorEvery
	}
	return liveTick
}
