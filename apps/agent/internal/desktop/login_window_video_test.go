package desktop

import (
	"image"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktopvideo"
)

// withFakeVideo gives m a working encoder check, SFU and encoder, all fakes,
// and marks it watched, as videoFixture does.
func withFakeVideo(m *Manager) *[]*fakeSink {
	sinks := &[]*fakeSink{}
	paced(m, true)
	m.live.mu.Lock()
	m.live.running = true
	m.live.video.check = checked(true)
	m.live.video.newSink = func(id string, signal func(desktopvideo.Signal) bool) videoSink {
		s := &fakeSink{id: id, done: make(chan struct{})}
		*sinks = append(*sinks, s)
		return s
	}
	m.live.video.newEncoder = func(cfg desktopvideo.Config) (desktopvideo.Encoder, error) {
		return &fakeEncoder{cfg: cfg}, nil
	}
	m.live.mu.Unlock()
	return sinks
}

// Before anyone signs in, the Agent has no screen of its own: the login
// window's picture comes from the helper, so no H.264 is offered or started
// and the view stays on the helper's JPEG frames.
func TestBeforeLoginOffersNoVideoAndKeepsTheLoginWindowOnPictures(t *testing.T) {
	m, _, _ := beforeLoginFixture(t)
	sinks := withFakeVideo(m)
	if m.VideoAvailable() {
		t.Fatal("no screen of its own: the hello must not offer desktop_video_v1")
	}
	m.VideoStart("s1")
	if s := nextSignal(t, m); s.Action != "ended" || s.StreamID != "s1" || s.Reason != "no screen of its own: the login window goes as pictures" {
		t.Fatalf("a start from a Relay that still offered video is refused: %+v", s)
	}
	if len(*sinks) != 0 {
		t.Fatalf("no publication at the login window, got %d", len(*sinks))
	}
	if msg := m.liveFrame(); msg["state"] != LiveStateLive || msg["lock"] != LockLoginWindow || msg["data"] == nil {
		t.Fatalf("the login window still goes as a whole picture: %v", msg)
	}
}

// Once the owner's own session is on the screen, video is offered and sent
// exactly as on any signed-in computer, with the helper still installed.
func TestSignedInWithTheHelperInstalledStillOffersAndSendsVideo(t *testing.T) {
	m, f, _ := fixture(t)
	m.UseLoginWindow(&fakeLoginWindow{picture: loginPNG(t, 320, 200)})
	sinks := withFakeVideo(m)
	if m.helperServes() {
		t.Fatal("an Agent with its own screen is not served by the helper")
	}
	if !m.VideoAvailable() {
		t.Fatal("signed in: the hello offers desktop_video_v1 as before")
	}
	m.VideoStart("s1")
	if len(*sinks) != 1 || (*sinks)[0].id != "s1" {
		t.Fatalf("signed in: the publication starts, got %d", len(*sinks))
	}
	sink := (*sinks)[0]
	sink.mu.Lock()
	sink.ready = true
	sink.mu.Unlock()
	paintRect(f, image.Rect(0, 0, 100, 100))
	if msg := m.liveFrame(); msg == nil || msg["lock"] != nil {
		t.Fatalf("the owner's own screen, not the login window: %v", msg)
	}
	if got := sink.written(); len(got) != 1 || !got[0].Key {
		t.Fatalf("the owner's screen goes into the video, from a key frame: %+v", got)
	}
}

// The before-login Agent ends once the owner signs in, and the owner's usual
// Agent takes over with its own screen: the same Manager state then offers
// video again, which the Relay passes to the open view (agentHello).
func TestAfterSignInTheScreenOfItsOwnOffersVideoAgain(t *testing.T) {
	m, p, _ := beforeLoginFixture(t)
	withFakeVideo(m)
	if m.VideoAvailable() {
		t.Fatal("at the login window: no video")
	}
	p.mu.Lock()
	p.reason, p.notReady = "", nil
	p.mu.Unlock()
	if !m.VideoAvailable() {
		t.Fatal("the owner's session on the screen: video is offered again")
	}
}

// signedInWithHelper is the owner's usual Agent, signed in at the screen,
// with the login window helper installed for this account.
func signedInWithHelper(t *testing.T) (*Manager, *beforeLoginPlatform, *fakePlatform, *[]*fakeSink) {
	m, f, _ := fixture(t)
	p := &beforeLoginPlatform{fakePlatform: f}
	m.p = p
	m.UseLoginWindow(&fakeLoginWindow{picture: loginPNG(t, 320, 200)})
	return m, p, f, withFakeVideo(m)
}

// The owner's session is switched out to the login window after the hello
// offered video, while the Agent stays connected: a start that arrives then
// is refused at once, so the viewer goes back to pictures without waiting
// out its own timeouts.
func TestAStartAfterTheLoginWindowTookTheScreenIsRefused(t *testing.T) {
	m, p, _, sinks := signedInWithHelper(t)
	if !m.VideoAvailable() {
		t.Fatal("signed in: the hello offers video")
	}
	p.set(LockLoginWindow)
	if m.VideoAvailable() {
		t.Fatal("at the login window: the next hello offers none")
	}
	m.VideoStart("s1")
	if s := nextSignal(t, m); s.Action != "ended" || s.StreamID != "s1" {
		t.Fatalf("a start from the earlier hello is refused: %+v", s)
	}
	if len(*sinks) != 0 {
		t.Fatalf("no publication at the login window, got %d", len(*sinks))
	}
	p.set("")
	if !m.VideoAvailable() {
		t.Fatal("back at the owner's session: video is offered again")
	}
}

// Video that runs when the login window takes the screen ends at the next
// frame, which is the helper's picture, as JPEG.
func TestRunningVideoEndsWhenTheLoginWindowTakesTheScreen(t *testing.T) {
	m, p, f, sinks := signedInWithHelper(t)
	m.VideoStart("s1")
	sink := (*sinks)[0]
	sink.mu.Lock()
	sink.ready = true
	sink.mu.Unlock()
	paintRect(f, image.Rect(0, 0, 100, 100))
	m.liveFrame()
	if len(sink.written()) != 1 {
		t.Fatal("signed in, the screen goes into the video")
	}
	p.set(LockLoginWindow)
	msg := m.liveFrame()
	if msg["state"] != LiveStateLive || msg["lock"] != LockLoginWindow || msg["data"] == nil {
		t.Fatalf("the login window as a whole picture: %v", msg)
	}
	if !sink.stopped || m.videoSink("s1") != nil {
		t.Fatal("the publication ends, so the viewers go back to pictures")
	}
	if len(sink.written()) != 1 {
		t.Fatal("the login window never goes into the video")
	}
}

// One line a session: the first picture sent, or that none was.
func TestLiveLogsOneLineASession(t *testing.T) {
	m, _, _ := fixture(t)
	var lines []string
	m.UseLog(func(level, message string) { lines = append(lines, level+" "+message) })
	start := time.Unix(1000, 0)
	f := liveFirst{start: start}
	m.note(&f, liveLocked(LockLoginWindow), true, start.Add(time.Second))
	m.note(&f, nil, false, start.Add(2*time.Second))
	if len(lines) != 0 || f.done {
		t.Fatalf("nothing yet: %v", lines)
	}
	frame := map[string]any{"state": LiveStateLive, "lock": LockLoginWindow, "width": 1280, "height": 720, "data": "QUJD", "seq": 1}
	m.note(&f, frame, true, start.Add(3*time.Second))
	if len(lines) != 1 || !f.done || lines[0] != "info Live Desktop: first picture sent after 3s (1280x720, whole picture, 4 bytes, lock login_window)" {
		t.Fatalf("the first picture: %v", lines)
	}

	quiet := liveFirst{start: start}
	m.note(&quiet, liveLocked(LockLoginWindow), true, start.Add(time.Second))
	m.note(&quiet, nil, false, start.Add(liveQuietAfter))
	if len(lines) != 2 || !quiet.done || lines[1] != "warn Live Desktop: no picture sent in 10s (last: locked, login_window)" {
		t.Fatalf("no picture in time: %v", lines)
	}
}
