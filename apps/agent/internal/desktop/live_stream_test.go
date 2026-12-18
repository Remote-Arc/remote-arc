package desktop

import (
	"errors"
	"image"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktopvideo"
)

// streamPlatform is a fake platform whose display streams.
type streamPlatform struct {
	*fakePlatform
	mu      sync.Mutex
	clock   uint64
	usable  bool
	windows []Window
	// screens are where a check sees the displays.
	screens []Rect
	asked   []Rect
	fps     []int
	width   int
	height  int
	stream  *fakeStream
	failure error
}

func (p *streamPlatform) StreamDisplay(display Rect, maxWidth, fps int) (screenStream, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.asked, p.fps = append(p.asked, display), append(p.fps, fps)
	if p.failure != nil {
		return nil, p.failure
	}
	p.stream = &fakeStream{width: min(p.width, maxWidth), height: p.height, frames: make(chan *fakeFrame, 8)}
	return p.stream, nil
}

// StreamCheck reads the fake screen over a millisecond of its own clock.
func (p *streamPlatform) StreamCheck() streamCheck {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.clock += uint64(time.Millisecond)
	check := streamCheck{from: p.clock, usable: p.usable, windows: slices.Clone(p.windows), displays: slices.Clone(p.screens)}
	p.clock += uint64(time.Millisecond)
	check.to = p.clock
	return check
}

func (p *streamPlatform) set(usable bool, windows ...Window) {
	p.mu.Lock()
	p.usable, p.windows = usable, windows
	p.mu.Unlock()
}

// shown is when a frame arriving now is shown: a little later, and
// liveStreamCompose after the last check.
func (p *streamPlatform) shown() uint64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.clock += uint64(liveStreamCompose)
	return p.clock + uint64(10*time.Millisecond)
}

func (p *streamPlatform) current() *fakeStream {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.stream
}

type fakeStream struct {
	width, height int
	frames        chan *fakeFrame
	mu            sync.Mutex
	stopped       bool
	ended         bool
}

func (s *fakeStream) Size() (int, int) { return s.width, s.height }

func (s *fakeStream) Next(wait time.Duration) streamFrame {
	select {
	case f := <-s.frames:
		return f
	case <-time.After(wait):
		return nil
	}
}

func (s *fakeStream) Stop() {
	s.mu.Lock()
	s.stopped = true
	s.mu.Unlock()
}

// end is the capture stopping by itself: no frame comes any more.
func (s *fakeStream) end() {
	s.mu.Lock()
	s.ended = true
	s.mu.Unlock()
}

func (s *fakeStream) Ended() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ended
}

func (s *fakeStream) isStopped() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stopped
}

type fakeFrame struct {
	width, height int
	at            uint64
	mu            sync.Mutex
	painted       []image.Rectangle
	paintErr      error
	released      int
}

func (f *fakeFrame) Size() (int, int) { return f.width, f.height }
func (f *fakeFrame) At() uint64       { return f.at }
func (f *fakeFrame) Paint(rects []image.Rectangle) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.painted = append(f.painted, rects...)
	return f.paintErr
}
func (f *fakeFrame) Release() {
	f.mu.Lock()
	f.released++
	f.mu.Unlock()
}
func (f *fakeFrame) state() ([]image.Rectangle, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.painted), f.released
}

// surfaceEncoder records the frames it encodes as they are. While refine is
// above zero it would sharpen a still picture that many more times.
type surfaceEncoder struct {
	fakeEncoder
	mu       sync.Mutex
	surfaces []desktopvideo.Surface
	keys     []bool
	closed   bool
	refine   int
}

func (e *surfaceEncoder) Refining() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.refine > 0
}

func (e *surfaceEncoder) EncodeSurface(s desktopvideo.Surface, key bool) (desktopvideo.Frame, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if w, h := s.Size(); w != e.cfg.Width || h != e.cfg.Height {
		return desktopvideo.Frame{}, desktopvideo.ErrEncode
	}
	e.surfaces, e.keys = append(e.surfaces, s), append(e.keys, key)
	e.refine = max(e.refine-1, 0)
	return desktopvideo.Frame{Data: []byte{0, 0, 0, 1, 0x65}, Key: key}, nil
}

func (e *surfaceEncoder) Close() {
	e.mu.Lock()
	e.closed = true
	e.mu.Unlock()
}

func (e *surfaceEncoder) encoded() ([]desktopvideo.Surface, []bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Clone(e.surfaces), slices.Clone(e.keys)
}

// streamFixture is a watched Manager with a ready publication every viewer
// plays, on a platform whose 2732x1536 display streams at 2560x1440.
func streamFixture(t *testing.T) (*Manager, *streamPlatform, *fakeSink, *[]*surfaceEncoder, *[]*fakeEncoder) {
	t.Helper()
	m, f, clock := fixture(t)
	p := &streamPlatform{fakePlatform: f, usable: true, windows: f.windows, screens: displayBounds(f.displays), width: 2560, height: 1440}
	m = newManager(p, func() time.Time { return *clock })
	paced(m, true)
	surfaces, captures := &[]*surfaceEncoder{}, &[]*fakeEncoder{}
	var sink *fakeSink
	m.live.mu.Lock()
	m.live.running = true
	m.live.video.check = checked(true)
	m.live.video.newSink = func(id string, _ func(desktopvideo.Signal) bool) videoSink {
		sink = &fakeSink{id: id, ready: true, done: make(chan struct{})}
		return sink
	}
	m.live.video.newEncoder = func(cfg desktopvideo.Config) (desktopvideo.Encoder, error) {
		if cfg.FPS >= liveStreamLowFPS {
			e := &surfaceEncoder{fakeEncoder: fakeEncoder{cfg: cfg}}
			*surfaces = append(*surfaces, e)
			return e, nil
		}
		e := &fakeEncoder{cfg: cfg}
		*captures = append(*captures, e)
		return e, nil
	}
	m.live.mu.Unlock()
	m.VideoStart("s1")
	m.LiveVideoOnly(true)
	t.Cleanup(m.stopStream)
	return m, p, sink, surfaces, captures
}

func waitEncoded(t *testing.T, e *surfaceEncoder, n int) ([]desktopvideo.Surface, []bool) {
	t.Helper()
	waitVideo(t, "the stream encodes the frame", func() bool {
		surfaces, _ := e.encoded()
		return len(surfaces) >= n
	})
	return e.encoded()
}

// While every viewer plays the video, frames come from the display's stream
// at its own resolution and 60 a second, not from captures. A protected
// window is painted over wherever the check before the frame or the one
// after it saw it, scaled to the frame and rounded outwards; the frame goes
// out as it is, a key frame first, and the Relay gets only its details.
func TestStreamedFramesAreMaskedWhereverEitherCheckSawAProtectedWindow(t *testing.T) {
	m, p, sink, surfaces, _ := streamFixture(t)
	editor, vault := p.windows[0], p.windows[1]
	msg := m.liveFrame()
	if msg["video"] != true || msg["data"] != nil || msg["width"] != 2560 || msg["height"] != 1440 || msg["cursor"] == nil {
		t.Fatalf("the Relay gets the streamed frame's details: %v", msg)
	}
	if p.asked[0] != p.displays[0].Bounds || p.fps[0] != liveStreamFPS {
		t.Fatalf("the display under the pointer streams at %d fps: %v", p.fps[0], p.asked)
	}
	if len(*surfaces) != 1 || (*surfaces)[0].cfg != (desktopvideo.Config{Width: 2560, Height: 1440, FPS: 60, Bitrate: 2560 * 1440 * 60 / 20}) {
		t.Fatalf("one encoder at the stream's size: %+v", *surfaces)
	}
	// The vault moves between the check before the frame and the one after.
	moved := vault
	moved.Bounds = Rect{0, 1000, 683, 384}
	frame := &fakeFrame{width: 2560, height: 1440, at: p.shown()}
	p.set(true, editor, moved)
	p.current().frames <- frame
	got, keys := waitEncoded(t, (*surfaces)[0], 1)
	if got[0] != frame || !keys[0] {
		t.Fatalf("the frame is encoded as it is, a key frame first: %v", keys)
	}
	painted, released := frame.state()
	// 1300,0 600x400 of a 2732x1536 display is x 1218 to 1781, y 0 to 375
	// of the frame; 0,1000 683x384 ends at 639.97 and 1297.5.
	want := []image.Rectangle{image.Rect(1218, 0, 1781, 375), image.Rect(0, 937, 640, 1298)}
	if !slices.Equal(painted, want) || released != 0 {
		t.Fatalf("painted %v (released %d), want %v", painted, released, want)
	}
	if len(sink.written()) != 1 {
		t.Fatal("the encoded frame goes to the publication")
	}
	// The next frame replaces it, which gives the first back.
	next := &fakeFrame{width: 2560, height: 1440, at: p.shown()}
	p.current().frames <- next
	waitEncoded(t, (*surfaces)[0], 2)
	if _, released := frame.state(); released != 1 {
		t.Fatal("an older frame is given back once the next is sent")
	}
	// The details now count the masked window, once.
	m.live.mu.Lock()
	m.live.video.detailsAt = time.Time{}
	m.live.mu.Unlock()
	if msg := m.liveFrame(); msg["masked_windows"] != 1 {
		t.Fatalf("one protected window: %v", msg)
	}
}

// A frame is sent only when a check made liveStreamCompose before it is
// shown is still known; one shown sooner after every check kept is dropped.
func TestStreamDropsAFrameNoCheckCameBefore(t *testing.T) {
	m, p, sink, surfaces, _ := streamFixture(t)
	m.liveFrame()
	p.mu.Lock()
	soon := p.clock + uint64(liveStreamCompose) - uint64(time.Millisecond)
	p.mu.Unlock()
	for _, at := range []uint64{0, soon} {
		old := &fakeFrame{width: 2560, height: 1440, at: at}
		p.current().frames <- old
		waitVideo(t, "the frame is given back", func() bool { _, released := old.state(); return released == 1 })
		if painted, _ := old.state(); len(painted) != 0 {
			t.Fatal("nor painted")
		}
	}
	if got, _ := (*surfaces)[0].encoded(); len(got) != 0 || len(sink.written()) != 0 {
		t.Fatal("a frame no check came long enough before is never encoded")
	}
	good := &fakeFrame{width: 2560, height: 1440, at: p.shown()}
	p.current().frames <- good
	waitEncoded(t, (*surfaces)[0], 1)
}

// The in-process check after a frame finds the screen locked: the frame is
// given back unsent and the stream ends; the live loop's own lock check
// stops a running stream at once.
func TestStreamEndsWhenTheScreenLocks(t *testing.T) {
	m, p, sink, surfaces, _ := streamFixture(t)
	m.liveFrame()
	stream := p.current()
	p.set(false)
	locked := &fakeFrame{width: 2560, height: 1440, at: p.shown()}
	stream.frames <- locked
	waitVideo(t, "the stream ends", stream.isStopped)
	if got, _ := (*surfaces)[0].encoded(); len(got) != 0 || len(sink.written()) != 0 {
		t.Fatal("a frame checked while locked is never sent")
	}
	if _, released := locked.state(); released != 1 {
		t.Fatal("the frame is given back")
	}

	// A stream that ended by itself waits before another.
	p.set(true, p.windows...)
	m.liveFrame()
	if len(p.asked) != 1 {
		t.Fatalf("no new stream straight away: %d", len(p.asked))
	}
	m.live.mu.Lock()
	m.live.stream.retryAt = time.Time{}
	m.live.mu.Unlock()
	m.liveFrame()
	if len(p.asked) != 2 {
		t.Fatal("a new stream once the wait is over")
	}
	p.fakePlatform.locked = true
	if msg := m.liveFrame(); msg["state"] != LiveStateLocked || !p.current().isStopped() {
		t.Fatalf("the lock check stops the stream: %v", msg)
	}
}

// The streamed display moves or changes size while it streams: rearranged
// beside another, or set to a new resolution with the same pixels. Window
// bounds are where they are now, so a mask for where the display was would
// miss a protected window on it. The first check that sees the display
// elsewhere drops the frame and ends the stream; no frame goes out unmasked.
func TestStreamEndsWhenItsDisplayMoves(t *testing.T) {
	for _, moved := range []Rect{{-2732, 0, 2732, 1536}, {0, 0, 3024, 1964}} {
		m, p, sink, surfaces, _ := streamFixture(t)
		editor, vault := p.windows[0], p.windows[1]
		m.liveFrame()
		stream := p.current()
		start := p.asked[0]
		shift := func(w Window) Window {
			w.Bounds.X += moved.X - start.X
			return w
		}
		p.mu.Lock()
		p.screens = []Rect{moved}
		p.mu.Unlock()
		p.set(true, shift(editor), shift(vault))
		for i := 0; i < 3; i++ {
			stream.frames <- &fakeFrame{width: 2560, height: 1440, at: p.shown()}
		}
		waitVideo(t, "the stream ends", stream.isStopped)
		if got, _ := (*surfaces)[0].encoded(); len(got) != 0 || len(sink.written()) != 0 {
			t.Fatalf("%v: a frame of a moved display is never sent with a mask for where it was", moved)
		}
		m.stopStream()
	}
}

// A viewer back on JPEG needs captured frames: the stream stops and the
// capture encoder starts afresh, so the video goes on from a key frame.
func TestStreamStopsForAViewerOnJPEG(t *testing.T) {
	m, p, sink, surfaces, captures := streamFixture(t)
	m.liveFrame()
	frame := &fakeFrame{width: 2560, height: 1440, at: p.shown()}
	p.current().frames <- frame
	waitEncoded(t, (*surfaces)[0], 1)
	m.LiveVideoOnly(false)
	msg := m.liveFrame()
	if !p.current().isStopped() || msg["data"] == nil && msg["patches"] == nil {
		t.Fatalf("the stream stops and the frame is captured: %v", msg)
	}
	if _, released := frame.state(); released != 1 {
		t.Fatal("the stream's last frame is given back")
	}
	if len(*captures) != 1 || !(*captures)[0].keys[0] || len(sink.written()) != 2 {
		t.Fatalf("the captured frame starts the video again from a key frame: %d encoders", len(*captures))
	}
}

// A viewer that asks for a key frame while the screen is still gets the last
// frame again as one; a stream that cannot start, or whose frame cannot be
// painted, leaves Live Desktop on captures for a while.
func TestStreamAnswersKeyRequestsAndFallsBackWhenItFails(t *testing.T) {
	m, p, sink, surfaces, _ := streamFixture(t)
	m.liveFrame()
	frame := &fakeFrame{width: 2560, height: 1440, at: p.shown()}
	p.current().frames <- frame
	waitEncoded(t, (*surfaces)[0], 1)
	sink.mu.Lock()
	sink.key = true
	sink.mu.Unlock()
	got, keys := waitEncoded(t, (*surfaces)[0], 2)
	if got[1] != frame || !keys[1] {
		t.Fatal("the last frame again, as a key frame")
	}

	// Paint fails: the frame is never encoded and captures take over.
	bad := &fakeFrame{width: 2560, height: 1440, at: p.shown(), paintErr: errors.New("locked buffer")}
	p.current().frames <- bad
	waitVideo(t, "the stream ends", p.current().isStopped)
	if got, _ := (*surfaces)[0].encoded(); len(got) != 2 {
		t.Fatal("a frame that could not be masked is never encoded")
	}
	if msg := m.liveFrame(); msg["video"] != true || len(p.asked) != 1 {
		t.Fatalf("the next frame is captured and sent as video: %v", msg)
	}
	m.live.mu.Lock()
	wait := m.live.stream.retryAt.Sub(m.now())
	m.live.mu.Unlock()
	if wait != liveStreamBroken {
		t.Fatalf("a failed stream is not tried again for %v, got %v", liveStreamBroken, wait)
	}

	// Data saver streams smaller and slower; a stream that cannot start
	// waits as long.
	m.live.mu.Lock()
	m.live.stream.retryAt, m.live.quality = time.Time{}, "low"
	m.live.mu.Unlock()
	m.liveFrame()
	if p.fps[1] != liveStreamLowFPS || p.current().width != liveStreamLowWidth {
		t.Fatalf("data saver: %d fps, %d wide", p.fps[1], p.current().width)
	}
	if e := (*surfaces)[len(*surfaces)-1]; e.cfg.Bitrate != liveStreamLowBitrate {
		t.Fatalf("data saver bitrate %d", e.cfg.Bitrate)
	}
	m.stopStream()
	m.live.mu.Lock()
	m.live.stream.retryAt = time.Time{}
	m.live.mu.Unlock()
	p.failure = errors.New("no permission")
	paintRect(p.fakePlatform, image.Rect(0, 0, 50, 50))
	if msg := m.liveFrame(); msg["video"] != true || len(p.asked) != 3 || m.liveStreamWanted() {
		t.Fatalf("captures go on, and no stream is tried again for a while: %v", msg)
	}
}

// The capture stops by itself after a frame went out: the display can no
// longer be read, or the system ended the stream. Sending the last frame
// again would show a frozen picture of a screen that goes on changing, so
// the stream ends at once, even when a viewer asks for a key frame; the
// next frame is captured, and a stream is tried again a little later.
func TestStreamEndsWhenTheCaptureStops(t *testing.T) {
	m, p, sink, surfaces, _ := streamFixture(t)
	m.liveFrame()
	stream := p.current()
	stream.frames <- &fakeFrame{width: 2560, height: 1440, at: p.shown()}
	waitEncoded(t, (*surfaces)[0], 1)
	stream.end()
	sink.mu.Lock()
	sink.key = true
	sink.mu.Unlock()
	waitVideo(t, "the stream ends", stream.isStopped)
	if got, _ := (*surfaces)[0].encoded(); len(got) != 1 {
		t.Fatalf("the last frame is not sent again once the capture stopped: %d frames", len(got))
	}
	if msg := m.liveFrame(); msg["video"] != true || len(p.asked) != 1 {
		t.Fatalf("the next frame is captured and sent as video: %v", msg)
	}
	m.live.mu.Lock()
	wait := m.live.stream.retryAt.Sub(m.now())
	m.live.mu.Unlock()
	if wait != liveStreamRetry {
		t.Fatalf("a new stream is tried after %v, got %v", liveStreamRetry, wait)
	}
	m.live.mu.Lock()
	m.live.stream.retryAt = time.Time{}
	m.live.mu.Unlock()
	m.liveFrame()
	if len(p.asked) != 2 || p.current() == stream {
		t.Fatal("a new stream once the wait is over")
	}
}

// A still screen sends its last frame again while the encoder still
// sharpens it, without waiting the still screen's keepalive, and stops once
// it is sharp.
func TestStreamSendsAStillFrameAgainWhileTheEncoderSharpensIt(t *testing.T) {
	m, p, _, surfaces, _ := streamFixture(t)
	m.liveFrame()
	frame := &fakeFrame{width: 2560, height: 1440, at: p.shown()}
	p.current().frames <- frame
	enc := (*surfaces)[0]
	waitEncoded(t, enc, 1)
	enc.mu.Lock()
	enc.refine = 3
	enc.mu.Unlock()
	got, keys := waitEncoded(t, enc, 4)
	for i, s := range got {
		if s != frame || (i > 0 && keys[i]) {
			t.Fatalf("encode %d: the same frame again, not a key frame", i)
		}
	}
	time.Sleep(3 * liveStreamWait)
	if got, _ := enc.encoded(); len(got) != 4 {
		t.Fatalf("a sharp still frame is not sent again before the keepalive: %d encodes", len(got))
	}
}

// A streamed frame is stamped with when its picture was on the screen,
// read on the stream's own clock by the check made as it arrives, not when
// it is sent after its checks and encoding; the same picture sent again
// while the encoder sharpens it is stamped when it is sent.
func TestStreamStampsAFrameWithWhenItWasShown(t *testing.T) {
	m, p, sink, surfaces, _ := streamFixture(t)
	m.liveFrame()
	p.mu.Lock()
	p.clock += uint64(liveStreamCompose + 50*time.Millisecond)
	// The check made as it arrives ends 2 ms on: 30 ms after the picture.
	frame := &fakeFrame{width: 2560, height: 1440, at: p.clock - uint64(28*time.Millisecond)}
	p.mu.Unlock()
	before := time.Now()
	p.current().frames <- frame
	enc := (*surfaces)[0]
	waitEncoded(t, enc, 1)
	enc.mu.Lock()
	enc.refine = 1
	enc.mu.Unlock()
	waitEncoded(t, enc, 2)
	after := time.Now()
	written := sink.written()
	if len(written) < 2 {
		t.Fatalf("%d frames written", len(written))
	}
	if at := written[0].At; at.Before(before.Add(-30*time.Millisecond)) || at.After(after.Add(-30*time.Millisecond)) {
		t.Fatalf("stamped %v after the frame was sent for, want 30 ms before the check that followed it", at.Sub(before))
	}
	if !written[1].At.IsZero() {
		t.Fatal("the same picture sent again is stamped when it is sent")
	}
}

func TestStreamShownAt(t *testing.T) {
	now := time.Now()
	for _, c := range []struct {
		at, checked uint64
		want        time.Time
	}{
		{at: 5_000_000, checked: 25_000_000, want: now.Add(-20 * time.Millisecond)},
		{at: 25_000_000, checked: 25_000_000, want: now},
		{at: 40_000_000, checked: 25_000_000, want: now}, // not shown yet
		{at: 0, checked: 25_000_000, want: now},          // not known
	} {
		if got := streamShownAt(c.at, c.checked, now); !got.Equal(c.want) {
			t.Errorf("shown at %d, checked at %d: %v, want %v", c.at, c.checked, got.Sub(now), c.want.Sub(now))
		}
	}
}

// Protected windows are masked at their place in the frame, rounded
// outwards, and counted once each; others, minimized ones and ones off the
// display are not.
func TestStreamMaskScalesProtectedWindowsToTheFrame(t *testing.T) {
	display := Rect{100, 50, 1000, 500}
	vault := Window{Handle: 7, App: "1password.exe", Bounds: Rect{90, 40, 211, 101}}
	moved := vault
	moved.Bounds = Rect{1000, 500, 500, 500}
	rects, masked := streamMask(display, 333, 167,
		[]Window{vault, {Handle: 8, App: "notepad.exe", Bounds: Rect{100, 50, 10, 10}}},
		[]Window{moved, {Handle: 9, App: "keepass.exe", Bounds: Rect{0, 0, 50, 50}}, {Handle: 10, App: "keepass.exe", Bounds: Rect{200, 200, 10, 10}, Minimized: true}},
	)
	// The vault's visible part, 100,50 to 301,141, ends at 66.9 and 30.4.
	want := []image.Rectangle{image.Rect(0, 0, 67, 31), image.Rect(299, 150, 333, 167)}
	if !slices.Equal(rects, want) || masked != 1 {
		t.Fatalf("rects %v masked %d, want %v and 1", rects, masked, want)
	}
	if liveStreamBitrate(1920, 1080, 60, false) != 6_220_800 || liveStreamBitrate(640, 360, 30, false) != 2_000_000 || liveStreamBitrate(3840, 2160, 60, false) != 12_000_000 {
		t.Fatal("bitrate is 0.05 bits a pixel a frame, from 2 to 12 Mbit/s")
	}
}

// A frame is masked with every check from the last one made
// liveStreamCompose before it is shown up to now: a protected window seen
// only in between still counts, and a locked screen in between drops it.
func TestStreamWindowsSpansEveryCheckSinceTheFramesPicture(t *testing.T) {
	ms := func(v int) uint64 { return uint64(time.Duration(v) * time.Millisecond) }
	vault := Window{Handle: 2, App: "1password.exe"}
	checks := []streamCheck{
		{to: ms(5), usable: true},
		{to: ms(10), usable: true},
		{to: ms(60), usable: true, windows: []Window{vault}},
		{to: ms(70), usable: true},
	}
	lists, ok := streamWindows(checks, ms(110))
	if !ok || len(lists) != 3 || len(lists[1]) != 1 {
		t.Fatalf("from the check at 10 ms on: %v %v", lists, ok)
	}
	if _, ok := streamWindows(checks, ms(104)); ok {
		t.Fatal("no check is 100 ms older than a frame shown at 104 ms")
	}
	checks[2].usable = false
	if _, ok := streamWindows(checks, ms(110)); ok {
		t.Fatal("a check that found the screen locked drops the frame")
	}
}
