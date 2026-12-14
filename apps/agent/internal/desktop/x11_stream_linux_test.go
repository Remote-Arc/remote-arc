//go:build linux

package desktop

import (
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jezek/xgb/xproto"
	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktopvideo"
)

// The stream checks the screen for every frame; logind's locked flag is read
// once, then kept, read again in the background once it is old, and read
// again before use once it is too old to trust.
func TestLockedHintReadsInTheBackgroundBetweenFrames(t *testing.T) {
	var reads atomic.Int32
	locked := atomic.Bool{}
	read := func() bool {
		reads.Add(1)
		return locked.Load()
	}
	h := lockedHint{every: 100 * time.Millisecond, stale: 400 * time.Millisecond}
	if h.get(read) || reads.Load() != 1 {
		t.Fatalf("the first look reads the flag: %d reads", reads.Load())
	}
	locked.Store(true)
	if h.get(read) || reads.Load() != 1 {
		t.Fatal("a fresh reading is kept")
	}
	time.Sleep(150 * time.Millisecond)
	if h.get(read) {
		t.Fatal("an old reading is still used while a new one is read")
	}
	waitVideo(t, "the background reading", func() bool { return reads.Load() == 2 })
	waitVideo(t, "the new reading kept", func() bool { return h.get(read) })

	locked.Store(false)
	time.Sleep(450 * time.Millisecond)
	if h.get(read) {
		t.Fatal("a reading too old to trust is read again before use")
	}
}

// In an X11 session with a window manager, Live Desktop streams the display
// while every viewer plays the video: the Relay gets the details, the
// publication a key frame at the display's own resolution and another frame
// when a window moves, and stopping the stream ends it. The Agent's own VP8
// encoder needs nothing installed, so only a display is needed.
func TestX11LiveDesktopStreamsTheDisplay(t *testing.T) {
	ownX11Display(t)
	if os.Getenv("DISPLAY") == "" {
		t.Skip("needs an X11 display; CI runs this under Xvfb with a window manager")
	}
	p := &x11Platform{}
	if err := p.Ready(); err != nil {
		t.Fatal(err)
	}
	if err := p.Start(); err != nil {
		t.Fatal(err)
	}
	// The window manager lists the fixture once it manages it; an empty
	// list reads as no desktop.
	fixtureConn, window, _ := fixtureX11Window(t)
	waitVideo(t, "the window manager lists the fixture", func() bool {
		windows, _ := p.Windows()
		return len(windows) > 0
	})
	check := p.StreamCheck()
	if !check.usable || check.to < check.from || check.from == 0 {
		t.Fatalf("an unlocked session with a window manager is usable, stamped on the frames' clock: %+v", check)
	}

	m := newManager(p, time.Now)
	var sink *fakeSink
	m.live.mu.Lock()
	m.live.running = true
	m.live.patch.paced = true
	m.live.video.check = checked(true)
	m.live.video.newSink = func(id string, _ func(desktopvideo.Signal) bool) videoSink {
		sink = &fakeSink{id: id, ready: true, done: make(chan struct{})}
		return sink
	}
	m.live.mu.Unlock()
	m.VideoStart("x11")
	m.LiveVideoOnly(true)
	defer m.endVideo()
	msg := m.liveFrame()
	displays, _ := p.Displays()
	if msg["video"] != true || msg["width"] != displays[0].Bounds.W || msg["height"] != displays[0].Bounds.H {
		t.Fatalf("a streamed frame at the display's own %v: %v", displays[0].Bounds, msg)
	}
	waitVideo(t, "a first frame", func() bool { return len(sink.written()) > 0 })
	if !sink.written()[0].Key {
		t.Fatal("the video starts from a key frame")
	}
	before := len(sink.written())
	xproto.ConfigureWindow(fixtureConn, window, xproto.ConfigWindowX, []uint32{40})
	fixtureConn.Sync()
	waitVideo(t, "a frame of the moved window", func() bool { return len(sink.written()) > before })
	m.stopStream()
	sent := len(sink.written())
	time.Sleep(200 * time.Millisecond)
	if len(sink.written()) != sent {
		t.Fatal("nothing is sent after the stream stops")
	}
}
