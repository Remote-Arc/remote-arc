//go:build windows && (amd64 || arm64)

package desktop

import (
	"errors"
	"os"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktopvideo"
)

// On a Windows desktop that is unlocked, Live Desktop streams the display
// under the pointer while every viewer plays the video: the Relay gets the
// details, the publication a key frame at the display's own resolution, and
// stopping the stream ends it. Where this session cannot duplicate the
// desktop (a service session, a display-only virtual adapter) it skips,
// unless REMOTEARC_DESKTOP_STREAM_TEST=1 says this computer must stream.
func TestWindowsLiveDesktopStreamsTheDisplay(t *testing.T) {
	p := &windowsPlatform{}
	if err := p.Ready(); err != nil {
		t.Fatal(err)
	}
	check := p.StreamCheck()
	if !check.usable {
		t.Skip("this session has no unlocked interactive desktop")
	}
	if check.to < check.from || check.from == 0 {
		t.Fatalf("a check is stamped on the frames' clock: from %d to %d", check.from, check.to)
	}
	displays, err := p.Displays()
	if err != nil {
		t.Fatal(err)
	}
	probe, err := p.StreamDisplay(displays[0].Bounds, liveStreamMaxWidth, liveStreamFPS)
	if errors.Is(err, desktopvideo.ErrUnsupported) && os.Getenv("REMOTEARC_DESKTOP_STREAM_TEST") != "1" {
		t.Skipf("this session cannot duplicate the desktop: %v", err)
	}
	if err != nil {
		t.Fatal(err)
	}
	probe.Stop()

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
	m.VideoStart("windows")
	m.LiveVideoOnly(true)
	defer m.endVideo()
	msg := m.liveFrame()
	width, _ := msg["width"].(int)
	if msg["video"] != true || width < 16 || width > liveStreamMaxWidth {
		t.Fatalf("the details of a streamed frame: %v", msg)
	}
	waitVideo(t, "a first frame", func() bool { return len(sink.written()) > 0 })
	if !sink.written()[0].Key {
		t.Fatal("the video starts from a key frame")
	}
	time.Sleep(time.Second)
	t.Logf("%v: %d frames in about a second of a %dx%v stream", msg["display"], len(sink.written()), width, msg["height"])
	m.stopStream()
	sent := len(sink.written())
	time.Sleep(200 * time.Millisecond)
	if len(sink.written()) != sent {
		t.Fatal("nothing is sent after the stream stops")
	}
}
