package desktop

import (
	"errors"
	"image"
	"sync"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktopvideo"
)

type fakeSink struct {
	id      string
	mu      sync.Mutex
	ready   bool
	key     bool
	frames  []desktopvideo.Frame
	answers []string
	failOn  int // Write fails at this frame; 0 never
	stopped bool
	done    chan struct{}
}

func (s *fakeSink) ID() string { return s.id }
func (s *fakeSink) Ready() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ready && !s.stopped
}
func (s *fakeSink) TakeKey() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := s.key
	s.key = false
	return key
}
func (s *fakeSink) Write(f desktopvideo.Frame) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.frames = append(s.frames, f)
	if s.failOn > 0 && len(s.frames) >= s.failOn {
		return errors.New("connection lost")
	}
	return nil
}
func (s *fakeSink) Answer(sdp string) {
	s.mu.Lock()
	s.answers = append(s.answers, sdp)
	s.mu.Unlock()
}
func (s *fakeSink) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.stopped {
		s.stopped = true
		close(s.done)
	}
}
func (s *fakeSink) Done() <-chan struct{} { return s.done }
func (s *fakeSink) written() []desktopvideo.Frame {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]desktopvideo.Frame(nil), s.frames...)
}

type fakeEncoder struct {
	cfg    desktopvideo.Config
	last   *image.RGBA
	keys   []bool
	closed bool
	fail   bool
}

func (e *fakeEncoder) Encode(img *image.RGBA, key bool) (desktopvideo.Frame, error) {
	if e.fail || img.Rect.Dx() != e.cfg.Width || img.Rect.Dy() != e.cfg.Height {
		return desktopvideo.Frame{}, desktopvideo.ErrEncode
	}
	e.keys = append(e.keys, key)
	e.last = img
	return desktopvideo.Frame{Data: []byte{0, 0, 0, 1, 0x65}, Key: key}, nil
}
func (e *fakeEncoder) Close() { e.closed = true }

// videoFixture is a watched Manager whose system encoder and SFU are fakes.
func videoFixture(t *testing.T) (*Manager, *fakePlatform, *time.Time, *[]*fakeSink, *[]*fakeEncoder) {
	m, f, clock := fixture(t)
	paced(m, true)
	sinks, encoders := &[]*fakeSink{}, &[]*fakeEncoder{}
	m.live.mu.Lock()
	m.live.running = true // as a watch would set, without starting the loop
	m.live.video.probe = func() bool { return true }
	m.live.video.newSink = func(id string, signal func(desktopvideo.Signal) bool) videoSink {
		s := &fakeSink{id: id, done: make(chan struct{})}
		*sinks = append(*sinks, s)
		return s
	}
	m.live.video.newEncoder = func(cfg desktopvideo.Config) (desktopvideo.Encoder, error) {
		e := &fakeEncoder{cfg: cfg}
		*encoders = append(*encoders, e)
		return e, nil
	}
	m.live.mu.Unlock()
	return m, f, clock, sinks, encoders
}

func nextSignal(t *testing.T, m *Manager) desktopvideo.Signal {
	t.Helper()
	select {
	case s := <-m.VideoSignals():
		return s
	case <-time.After(time.Second):
		t.Fatal("no video signal")
	}
	return desktopvideo.Signal{}
}

func waitVideo(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatal(what)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestLiveVideoStartsOnlyWhileWatchedAndWhereTheEncoderWorks(t *testing.T) {
	m, _, _, sinks, _ := videoFixture(t)
	m.live.mu.Lock()
	m.live.running = false
	m.live.mu.Unlock()
	m.VideoStart("s1")
	if s := nextSignal(t, m); s.Action != "ended" || s.StreamID != "s1" || s.Type != "desktop_video" || s.Reason != "Live Desktop is not capturing" {
		t.Fatalf("no one watches: %+v", s)
	}
	m.live.mu.Lock()
	m.live.running = true
	m.live.video.probe = func() bool { return false }
	m.live.mu.Unlock()
	m.VideoStart("s2")
	if s := nextSignal(t, m); s.Action != "ended" || s.StreamID != "s2" || s.Reason != "this computer's H.264 encoder is not available" {
		t.Fatalf("no system encoder: %+v", s)
	}
	m.live.mu.Lock()
	m.live.video.probe = func() bool { return true }
	m.live.mu.Unlock()
	m.VideoStart("bad id!")
	m.VideoStart("s3")
	m.VideoStart("s3")
	if len(*sinks) != 1 || (*sinks)[0].id != "s3" {
		t.Fatalf("one publication, under a valid name: %d", len(*sinks))
	}
	m.VideoStart("s4")
	if s := nextSignal(t, m); s.Action != "ended" || s.StreamID != "s4" || s.Reason != "another publication is running" {
		t.Fatalf("a second publication is refused, the first kept: %+v", s)
	}
	m.VideoAnswer("s4", "v=0 other")
	m.VideoAnswer("s3", "v=0 ours")
	if got := (*sinks)[0].answers; len(got) != 1 || got[0] != "v=0 ours" {
		t.Fatalf("answers go to their own publication: %v", got)
	}
	m.VideoStop("s4")
	if (*sinks)[0].stopped {
		t.Fatal("a stop for another name leaves the publication")
	}
	m.VideoStop("s3")
	waitVideo(t, "the publication ends when stopped", func() bool { return m.videoSink("s3") == nil })
}

func TestLiveVideoSendsTheMaskedFrameAsVideoAndOnlyItsDetailsToTheRelay(t *testing.T) {
	m, f, clock, sinks, encoders := videoFixture(t)
	m.VideoStart("s1")
	sink := (*sinks)[0]
	if frame := m.liveFrame(); frame["data"] == nil {
		t.Fatal("before the publication is connected, frames stay JPEG")
	}
	if len(sink.written()) != 0 {
		t.Fatal("nothing is encoded for a publication that is not ready")
	}
	sink.mu.Lock()
	sink.ready = true
	sink.mu.Unlock()

	// A viewer still on JPEG: both go out.
	paintRect(f, image.Rect(0, 0, 100, 100))
	if frame := m.liveFrame(); frame["data"] == nil && frame["patches"] == nil {
		t.Fatal("while a viewer is on JPEG, it still gets frames")
	}
	if got := sink.written(); len(got) != 1 || !got[0].Key {
		t.Fatalf("the video starts from a key frame: %+v", got)
	}
	enc := (*encoders)[0]
	if enc.cfg.Width != 1280 || enc.cfg.Height != 720 || enc.cfg.Bitrate != liveVideoBitrate {
		t.Fatalf("the encoder takes the frame's size: %+v", enc.cfg)
	}
	// Frame 630,30 is physical 1345,64, inside the password manager's window.
	if gray(enc.last, 630, 30) > 80 || gray(enc.last, 300, 300) < 200 {
		t.Fatalf("the video is the masked frame: window %d, elsewhere %d", gray(enc.last, 630, 30), gray(enc.last, 300, 300))
	}

	// Every viewer plays the video: no JPEG, the details only.
	m.LiveVideoOnly(true)
	paintRect(f, image.Rect(0, 0, 200, 200))
	frame := m.liveFrame()
	if frame == nil || frame["data"] != nil || frame["patches"] != nil || frame["video"] != true {
		t.Fatalf("video only: details without a picture: %v", frame)
	}
	if frame["width"] != 1280 || frame["height"] != 720 || frame["masked_windows"] != 1 || frame["cursor"] == nil || frame["state"] != LiveStateLive {
		t.Fatalf("the details keep size, masking count, pointers and state: %v", frame)
	}
	if got := sink.written(); len(got) != 2 || got[1].Key {
		t.Fatalf("the change went out as a delta frame: %+v", got)
	}
	paintRect(f, image.Rect(0, 0, 300, 300))
	if frame := m.liveFrame(); frame != nil {
		t.Fatalf("details that did not change are not sent again: %v", frame)
	}
	if len(sink.written()) != 3 {
		t.Fatal("but the change is encoded")
	}
	if m.liveFrame() != nil || len(sink.written()) != 3 {
		t.Fatal("an unchanged screen encodes nothing")
	}
	sink.mu.Lock()
	sink.key = true // a viewer lost the picture
	sink.mu.Unlock()
	if m.liveFrame() != nil {
		t.Fatal("a key frame request sends no details")
	}
	if got := sink.written(); len(got) != 4 || !got[3].Key {
		t.Fatalf("an unchanged screen is encoded again as a key frame: %d", len(got))
	}
	// A still screen is encoded again now and then, as a delta frame that
	// does not count as a change for the frame pace.
	m.live.mu.Lock()
	changedAt := m.live.pace.changedAt
	m.live.mu.Unlock()
	*clock = clock.Add(liveVideoStillEvery - time.Millisecond)
	if m.liveFrame() != nil || len(sink.written()) != 4 {
		t.Fatal("not before liveVideoStillEvery")
	}
	*clock = clock.Add(time.Millisecond)
	if m.liveFrame() != nil {
		t.Fatal("a still screen sends no details")
	}
	m.live.mu.Lock()
	still := m.live.pace.changedAt
	m.live.mu.Unlock()
	if got := sink.written(); len(got) != 5 || got[4].Key || still != changedAt {
		t.Fatalf("a still screen is encoded again as a delta frame, pace unchanged: %d frames", len(got))
	}
	*clock = clock.Add(liveVideoDetailsEvery)
	paintRect(f, image.Rect(0, 0, 400, 400))
	if frame := m.liveFrame(); frame == nil || frame["video"] != true {
		t.Fatal("the details are sent again after a while")
	}

	// Data saver: a new encoder at the lower bitrate, from a key frame.
	m.LiveOptions(-1, "low")
	paintRect(f, image.Rect(0, 0, 500, 500))
	m.liveFrame()
	if len(*encoders) != 2 || !enc.closed || (*encoders)[1].cfg.Bitrate != liveVideoLowBitrate || (*encoders)[1].cfg.Width != liveLowMaxWidth {
		t.Fatalf("data saver: %d encoders, old closed %v", len(*encoders), enc.closed)
	}
	if got := sink.written(); !got[len(got)-1].Key {
		t.Fatal("a new encoder starts from a key frame")
	}

	// A viewer back on JPEG gets a whole frame.
	m.LiveVideoOnly(false)
	paintRect(f, image.Rect(0, 0, 600, 600))
	if frame := m.liveFrame(); frame["data"] == nil {
		t.Fatalf("back on JPEG, from a whole frame: %v", frame)
	}
}

func TestLiveVideoFallsBackToJPEGWhenItFails(t *testing.T) {
	m, f, _, sinks, encoders := videoFixture(t)
	m.VideoStart("s1")
	sink := (*sinks)[0]
	sink.mu.Lock()
	sink.ready, sink.failOn = true, 2
	sink.mu.Unlock()
	m.LiveVideoOnly(true)
	if frame := m.liveFrame(); frame["video"] != true {
		t.Fatalf("video: %v", frame)
	}
	paintRect(f, image.Rect(0, 0, 100, 100))
	if frame := m.liveFrame(); frame["data"] == nil {
		t.Fatalf("a frame the SFU could not take goes out as JPEG instead: %v", frame)
	}
	waitVideo(t, "a failed publication ends", func() bool { return m.videoSink("s1") == nil })
	if m.liveVideoOnly() {
		t.Fatal("no publication, no video only")
	}

	// An encoder that cannot start ends the publication too.
	m.VideoStart("s2")
	sink = (*sinks)[1]
	sink.mu.Lock()
	sink.ready = true
	sink.mu.Unlock()
	m.live.mu.Lock()
	m.live.video.newEncoder = func(desktopvideo.Config) (desktopvideo.Encoder, error) { return nil, desktopvideo.ErrUnsupported }
	m.live.mu.Unlock()
	paintRect(f, image.Rect(0, 0, 200, 200))
	if frame := m.liveFrame(); frame["data"] == nil && frame["patches"] == nil {
		t.Fatalf("JPEG when the encoder cannot start: %v", frame)
	}
	if len(*encoders) != 1 {
		t.Fatal("a new publication starts a new encoder")
	}
	waitVideo(t, "the publication ends", func() bool { return m.videoSink("s2") == nil })
}

func TestLiveVideoCropsToEvenSidesAndEndsWithTheLoop(t *testing.T) {
	m, f, _, sinks, encoders := videoFixture(t)
	f.displays = []Display{{Bounds: Rect{0, 0, 1279, 719}, Primary: true}}
	m.VideoStart("s1")
	sink := (*sinks)[0]
	sink.mu.Lock()
	sink.ready = true
	sink.mu.Unlock()
	m.LiveVideoOnly(true)
	frame := m.liveFrame()
	if (*encoders)[0].cfg.Width != 1278 || (*encoders)[0].cfg.Height != 718 || len(sink.written()) != 1 {
		t.Fatalf("4:2:0 video needs even sides: %+v", (*encoders)[0].cfg)
	}
	if frame["width"] != 1278 || frame["height"] != 718 {
		t.Fatalf("the details give the video's size: %v", frame)
	}
	if every := m.liveFrameEvery(); every > liveVideoFastEvery {
		t.Fatalf("video frames come faster than JPEG ones: %v", every)
	}
	if m.liveStepEvery() != liveVideoStep {
		t.Fatal("the loop wakes often enough for video frames")
	}
	m.endVideo()
	if !sink.stopped || !(*encoders)[0].closed || m.liveVideoOnly() {
		t.Fatal("the publication and the encoder end with the loop")
	}
}
