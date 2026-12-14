//go:build darwin

package desktop

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/yaohuangguan/remote-arc/apps/agent/internal/desktopvideo"
)

// The in-process reads say what the scripts say: the same displays in the
// same order, the pointer where cursor.js finds it, and each window at the
// same place under the same app. They need no privacy permission.
func TestMacInProcessReadsMatchTheScripts(t *testing.T) {
	p := macSession(t)
	if err := loadCG(); err != nil {
		t.Fatal(err)
	}
	out, err := jxa("displays.js", 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	scripted, err := parseMacDisplays(out)
	if err != nil {
		t.Fatal(err)
	}
	displays, err := cgDisplays()
	if err != nil || len(displays) != len(scripted) {
		t.Fatalf("displays %+v, the script's %+v (%v)", displays, scripted, err)
	}
	for i := range displays {
		if displays[i] != scripted[i] {
			t.Fatalf("display %d is %+v, the script's %+v", i, displays[i], scripted[i])
		}
	}

	out, err = jxa("cursor.js", 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	var at struct{ X, Y int }
	if err := json.Unmarshal(out, &at); err != nil {
		t.Fatal(err)
	}
	x, y, err := cgCursor()
	if err != nil || max(x-at.X, at.X-x) > 40 || max(y-at.Y, at.Y-y) > 40 {
		t.Fatalf("pointer %d,%d (%v), the script's %d,%d", x, y, err, at.X, at.Y)
	}

	out, err = jxa("windows.js", 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	scriptWindows, err := parseMacWindows(out)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := cgWindows()
	if err != nil {
		t.Fatal(err)
	}
	byHandle := map[uintptr]Window{}
	for _, w := range macWindowsFrom(raw) {
		byHandle[w.Handle] = w
	}
	same := 0
	for _, want := range scriptWindows {
		got, ok := byHandle[want.Handle]
		if !ok {
			continue // opened or closed between the reads
		}
		if got.App != want.App || got.PID != want.PID {
			t.Fatalf("window %d is %q (%d), the script's %q (%d)", want.Handle, got.App, got.PID, want.App, want.PID)
		}
		same++
	}
	if len(scriptWindows) > 0 && same == 0 {
		t.Fatalf("no window in common: %d in-process, %d from the script", len(byHandle), len(scriptWindows))
	}
	if _, ok := cgIdle(); !ok {
		t.Fatal("the idle time is readable")
	}
	reason := p.LockReason()
	if usable := cgSessionUsable(); usable != (reason == "") && reason != LockScreen {
		t.Fatalf("in-process session usable %v, lock reason %q", usable, reason)
	}
	t.Logf("%d displays, %d windows in common, lock reason %q", len(displays), same, reason)
}

// On a Mac whose screen the test may record, whose desktop is unlocked and
// whose video encoder passes the check Live Desktop makes before it offers
// video, Live Desktop streams the display under the pointer while every
// viewer plays the video: the Relay gets the details, the publication a key
// frame at the display's own resolution, and stopping the stream ends it.
func TestMacLiveDesktopStreamsTheDisplay(t *testing.T) {
	p := macSession(t)
	if !desktopvideo.ScreenStreamAvailable() || !p.StreamCheck().usable {
		t.Skip("this process may not record the screen, or it is locked")
	}
	if !systemVideo.passed() {
		t.Skip("this Mac's video encoder fails its check, so Live Desktop sends JPEG frames")
	}
	m := newManager(p, time.Now)
	var sink *fakeSink
	m.live.mu.Lock()
	m.live.running = true
	m.live.patch.paced = true
	m.live.video.newSink = func(id string, _ func(desktopvideo.Signal) bool) videoSink {
		sink = &fakeSink{id: id, ready: true, done: make(chan struct{})}
		return sink
	}
	m.live.mu.Unlock()
	m.VideoStart("mac")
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
